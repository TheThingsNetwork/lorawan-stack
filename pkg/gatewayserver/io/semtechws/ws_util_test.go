// Copyright © 2019 The Things Network Foundation, The Things Industries B.V.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package semtechws_test

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"go.thethings.network/lorawan-stack/v3/pkg/cluster"
	"go.thethings.network/lorawan-stack/v3/pkg/component"
	componenttest "go.thethings.network/lorawan-stack/v3/pkg/component/test"
	"go.thethings.network/lorawan-stack/v3/pkg/config"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/io/mock"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/io/semtechws"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/io/semtechws/lbslns"
	mockis "go.thethings.network/lorawan-stack/v3/pkg/identityserver/mock"
	"go.thethings.network/lorawan-stack/v3/pkg/log"
	"go.thethings.network/lorawan-stack/v3/pkg/ttnpb"
	"go.thethings.network/lorawan-stack/v3/pkg/util/test"
)

// mockClock is a mock gateway clock.
// It rolls over every 32 bits, approximately every 72 minutes.
type mockClock struct {
	sessionID      uint16
	startTimeStamp uint32
	startTime      time.Time
}

// Start starts the gateway clock.
func (c *mockClock) Start(ctx context.Context, now time.Time) {
	// Set the clock to a random value on every start.
	c.startTimeStamp = rand.Uint32()
	c.sessionID = uint16(rand.Uint32())
	if c.sessionID&0xFF == 0 {
		// LoRa Basics Station never uses session 0.
		c.sessionID |= 0x01
	}
	c.startTime = now
}

// GetTimestamp returns the current timestamp.
func (c *mockClock) GetTimestamp() uint32 {
	return uint32(int64(c.startTimeStamp) + time.Since(c.startTime).Microseconds())
}

// GetXTime returns the timestamp in the LoRa Basics Station `xtime` format for the given time.
func (c *mockClock) GetXTimeForTime(t time.Time) int64 {
	ts := uint32(int64(c.startTimeStamp) + t.Sub(c.startTime).Microseconds())
	return int64(c.sessionID)<<48 | int64(ts)&semtechws.XTime48BitLSBMask
}

// GetXTime returns the timestamp in the LoRa Basics Station `xtime` format for the given timestamp.
func (c *mockClock) GetXTimeForTimestamp(ts uint32) int64 {
	return int64(c.sessionID)<<48 | int64(ts)&semtechws.XTime48BitLSBMask
}

var testRights = []ttnpb.Right{ttnpb.Right_RIGHT_GATEWAY_INFO, ttnpb.Right_RIGHT_GATEWAY_LINK}

func mustHavePeer(ctx context.Context, c *component.Component, role ttnpb.ClusterRole) {
	for range 20 {
		time.Sleep(20 * time.Millisecond)
		if _, err := c.GetPeer(ctx, role, nil); err == nil {
			return
		}
	}
	panic("could not connect to peer")
}

func withServer(t *testing.T, wsConfig semtechws.Config, rateLimitConf config.RateLimiting, f func(t *testing.T, is *mockis.MockDefinition, serverAddress string)) {
	ctx := log.NewContext(test.Context(), test.GetLogger(t))
	ctx, cancelCtx := context.WithCancel(ctx)
	defer cancelCtx()

	is, isAddr, closeIS := mockis.New(ctx)
	defer closeIS()

	c := componenttest.NewComponent(t, &component.Config{
		ServiceBase: config.ServiceBase{
			GRPC: config.GRPC{
				Listen:                      ":0",
				AllowInsecureForCredentials: true,
			},
			Cluster: cluster.Config{
				IdentityServer: isAddr,
			},
			FrequencyPlans: config.FrequencyPlansConfig{
				ConfigSource: "static",
				Static:       test.StaticFrequencyPlans,
			},
			RateLimiting: rateLimitConf,
		},
	})
	componenttest.StartComponent(t, c)
	defer c.Close()
	mustHavePeer(ctx, c, ttnpb.ClusterRole_ENTITY_REGISTRY)
	gs := mock.NewServer(c, is)

	web, err := semtechws.New(ctx, gs, lbslns.NewFormatter(maxValidRoundTripDelay), wsConfig)
	if err != nil {
		t.FailNow()
	}
	lis, err := net.Listen("tcp", serverAddress)
	if err != nil {
		t.FailNow()
	}
	defer lis.Close()
	go http.Serve(lis, web) // nolint:errcheck,gosec
	servAddr := fmt.Sprintf("ws://%s", lis.Addr().String())

	f(t, is, servAddr)
}

// PingPongHandler handles WS Ping Pong.
type PingPongHandler struct {
	errCh         chan error
	wsConn        *websocket.Conn
	wsConnMu      sync.RWMutex
	disablePong   bool
	numberOfPongs int
	skipPongs     int
	emptyPongs    bool
}

// New returns a new PingPongHandler.
func NewPingPongHandler(wsConn *websocket.Conn, disablePong bool, numberOfPongs int) *PingPongHandler {
	if !disablePong && numberOfPongs == 0 {
		numberOfPongs = math.MaxInt // allow unlimited
	}
	return &PingPongHandler{
		wsConn:        wsConn,
		errCh:         make(chan error),
		disablePong:   disablePong,
		numberOfPongs: numberOfPongs,
	}
}

// SkipPongs makes the handler not respond to the first n pings.
func (h *PingPongHandler) SkipPongs(n int) {
	h.skipPongs = n
}

// EmptyPongs makes the handler respond with pongs that do not echo the payload of the ping.
func (h *PingPongHandler) EmptyPongs() {
	h.emptyPongs = true
}

func (h *PingPongHandler) HandlePing(data string) error {
	if h.disablePong || h.numberOfPongs == 0 {
		return nil
	}
	if h.skipPongs > 0 {
		h.skipPongs--
		return nil
	}
	if h.emptyPongs {
		data = ""
	}
	h.wsConnMu.Lock()
	defer h.wsConnMu.Unlock()
	if err := h.wsConn.WriteControl(websocket.PongMessage, []byte(data), time.Time{}); err != nil {
		h.errCh <- err
	}
	h.numberOfPongs--
	return nil
}

// WriteMessage writes a message to the connection, synchronized with the pongs that the handler writes.
func (h *PingPongHandler) WriteMessage(t *testing.T, messageType int, data []byte) {
	t.Helper()
	h.wsConnMu.Lock()
	defer h.wsConnMu.Unlock()
	if err := h.wsConn.WriteMessage(messageType, data); err != nil {
		t.Fatalf("Failed to write message: %v", err)
	}
}

func (h *PingPongHandler) ErrCh() <-chan error {
	return h.errCh
}
