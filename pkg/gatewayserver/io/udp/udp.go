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

package udp

import (
	"context"
	"encoding/binary"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.thethings.network/lorawan-stack/v3/pkg/auth/rights"
	"go.thethings.network/lorawan-stack/v3/pkg/config"
	"go.thethings.network/lorawan-stack/v3/pkg/errors"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/io"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/scheduling"
	"go.thethings.network/lorawan-stack/v3/pkg/log"
	"go.thethings.network/lorawan-stack/v3/pkg/ratelimit"
	"go.thethings.network/lorawan-stack/v3/pkg/ttnpb"
	encoding "go.thethings.network/lorawan-stack/v3/pkg/ttnpb/udp"
	"go.thethings.network/lorawan-stack/v3/pkg/types"
	"go.thethings.network/lorawan-stack/v3/pkg/unique"
	"go.thethings.network/lorawan-stack/v3/pkg/workerpool"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type filteringItem struct {
	now       time.Time
	packetBuf []byte
	addr      *net.UDPAddr
}

type srv struct {
	ctx    context.Context
	config Config

	server      io.Server
	conn        *net.UDPConn
	connections sync.Map
	firewall    Firewall

	limitLogs ratelimit.Interface

	filterQueues sync.Map // netip.AddrPort -> filterQueue
	filterPool   workerpool.WorkerPool[filteringItem]
	processPool  workerpool.WorkerPool[encoding.Packet]
}

func (*srv) Protocol() string                          { return "udp" }
func (*srv) SupportsDownlinkClaim() bool               { return true }
func (*srv) DutyCycleStyle() scheduling.DutyCycleStyle { return scheduling.DefaultDutyCycleStyle }

var (
	limitLogsConfig      = config.RateLimitingProfile{MaxPerMin: 1}
	limitLogsStoreConfig = ratelimit.StoreConfig{Memory: config.RateLimitingMemory{MaxSize: 1 << 13}}
)

// Serve serves the UDP frontend.
func Serve(ctx context.Context, server io.Server, conn *net.UDPConn, conf Config) error {
	ctx = log.NewContextWithField(ctx, "namespace", "gatewayserver/io/udp")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var firewall Firewall = noopFirewall{}
	if conf.AddrChangeBlock > 0 {
		firewall = NewMemoryFirewall(ctx, conf.AddrChangeBlock)
	}
	if conf.RateLimiting.Enable {
		firewall = NewRateLimitingFirewall(firewall, conf.RateLimiting.Messages, conf.RateLimiting.Threshold)
	}
	limitLogs, err := ratelimit.NewProfile(ctx, limitLogsConfig, limitLogsStoreConfig)
	if err != nil {
		return err
	}
	s := &srv{
		ctx:      ctx,
		config:   conf,
		server:   server,
		conn:     conn,
		firewall: firewall,

		limitLogs: limitLogs,
	}
	s.processPool = workerpool.NewWorkerPool(workerpool.Config[encoding.Packet]{
		Component:  server,
		Context:    ctx,
		Name:       "udp_process",
		Handler:    s.handlePacket,
		MaxWorkers: conf.PacketHandlers,
		QueueSize:  conf.PacketBuffer,
	})
	s.filterPool = workerpool.NewWorkerPool(workerpool.Config[filteringItem]{
		Component:  server,
		Context:    ctx,
		Name:       "udp_filter",
		Handler:    s.preFilterPacket,
		MaxWorkers: conf.PacketHandlers,
		QueueSize:  conf.PacketBuffer,
	})
	go s.gc()
	go func() {
		<-ctx.Done()
		s.conn.Close()
	}()
	return s.read()
}

var errPacketType = errors.DefineInvalidArgument("packet_type", "invalid packet type")

func (s *srv) read() error {
	var buf [65507]byte
	for {
		n, addr, err := s.conn.ReadFromUDP(buf[:])
		if err != nil {
			if s.ctx.Err() == nil {
				log.FromContext(s.ctx).WithError(err).Warn("Read failed")
			}
			return err
		}
		ctx := log.NewContextWithField(s.ctx, "remote_addr", addr.String())
		registerMessageReceived(ctx)
		if err := s.filterPool.Publish(ctx, filteringItem{
			now:       time.Now(),
			packetBuf: slices.Clone(buf[:n]),
			addr:      addr,
		}); err != nil {
			log.FromContext(ctx).WithError(err).Warn("Drop packet")
			registerMessageDropped(ctx, err)
			continue
		}
	}
}

func (s *srv) preFilterPacket(ctx context.Context, item filteringItem) {
	addrPort := item.addr.AddrPort()

	type filterQueue struct {
		items  chan filteringItem
		closed chan struct{}
	}
	q := filterQueue{
		items:  make(chan filteringItem),
		closed: make(chan struct{}),
	}

	for {
		actual, loaded := s.filterQueues.LoadOrStore(addrPort, q)
		if loaded {
			// At this point we're not the goroutine which handles this address.
			// As such, we attempt to send the item to the channel.
			q := actual.(filterQueue) // nolint: revive
			select {
			case <-ctx.Done():
				return
			case q.items <- item:
				// The goroutine which handles this address has received the item.
				return
			case <-q.closed:
				// Between the actual load and store, and the channel write, the channel might have been closed.
				continue
			}
		}
		break
	}

	defer func() {
		if !s.filterQueues.CompareAndDelete(addrPort, q) {
			panic("unreachable")
		}
		close(q.closed)
	}()

	// At this point we are the goroutine which handles this address.
	// As such, we start by handling our own item.
	s.filterPacket(ctx, item)
	// Clear the item to allow GC to collect it.
	item = filteringItem{}

	for {
		select {
		case <-ctx.Done():
			return
		case item := <-q.items:
			// We have received an item from another goroutine which we need to handle.
			s.filterPacket(ctx, item)
		default:
			// We don't have any more work items.
			return
		}
	}
}

func (s *srv) filterPacket(ctx context.Context, item filteringItem) {
	logger := log.FromContext(ctx)
	now, packetBuf, addr := item.now, item.packetBuf, item.addr

	if err := ratelimit.Require(s.server.RateLimiter(), ratelimit.GatewayUDPTrafficResource(addr)); err != nil {
		if ratelimit.Require(s.limitLogs, ratelimit.NewCustomResource(addr.IP.String())) == nil {
			logger.WithError(err).Warn("Drop packet")
		}
		registerMessageDropped(ctx, err)
		return
	}

	packet := encoding.Packet{
		GatewayAddr: addr,
		ReceivedAt:  now,
	}
	if err := packet.UnmarshalBinary(packetBuf); err != nil {
		logger.WithError(err).Debug("Failed to unmarshal packet")
		registerMessageDropped(ctx, err)
		return
	}
	switch packet.PacketType {
	case encoding.PullData, encoding.PushData, encoding.TxAck:
	default:
		logger.WithField("packet_type", packet.PacketType).Debug("Invalid packet type for uplink")
		registerMessageDropped(ctx, errPacketType)
		return
	}
	if packet.GatewayEUI == nil {
		logger.Debug("No gateway EUI in uplink message")
		registerMessageDropped(ctx, errNoEUI)
		return
	}

	if err := s.firewall.Filter(packet); err != nil {
		registerMessageDropped(ctx, err)
		if !errors.IsResourceExhausted(err) {
			goto filtered
		}
		if ratelimit.Require(s.limitLogs, ratelimit.NewCustomResource(packet.GatewayEUI.String())) != nil {
			return
		}
	filtered:
		logger.WithError(err).Warn("Packet filtered")
		return
	}

	if err := s.processPool.Publish(ctx, packet); err != nil {
		logger.WithError(err).Warn("UDP packet publishing failed")
		registerMessageDropped(ctx, err)
		return
	}
	registerMessageForwarded(ctx, packet.PacketType)
}

func (s *srv) handlePacket(ctx context.Context, packet encoding.Packet) {
	eui := *packet.GatewayEUI
	ctx = log.NewContextWithField(ctx, "gateway_eui", eui)
	logger := log.FromContext(ctx)

	cs, err := s.connect(ctx, eui, packet.GatewayAddr)
	if err != nil {
		logger.WithError(err).Warn("Failed to connect")
		return
	}

	if err := s.handleUp(cs.io.Context(), cs, packet); err != nil {
		logger.WithError(err).Warn("Failed to handle upstream packet")
	}

	switch packet.PacketType {
	case encoding.PullData, encoding.PushData:
		if err := s.writeAckFor(packet); err != nil {
			logger.WithError(err).Warn("Failed to write acknowledgment")
		}
	}
}

var errConnectionNotReady = errors.DefineUnavailable("connection_not_ready", "connection is not ready")

func (s *srv) connect(ctx context.Context, eui types.EUI64, addr *net.UDPAddr) (*state, error) {
	cs := &state{
		ioWait:           make(chan struct{}),
		downlinkTaskDone: &sync.WaitGroup{},
		startHandleDown:  &sync.Once{},
		lastSeenPull:     time.Now().UnixNano(),
		lastSeenPush:     time.Now().UnixNano(),
	}
	val, loaded := s.connections.LoadOrStore(eui, cs)
	cs = val.(*state)
	if !loaded {
		var conn *io.Connection
		var err error
		defer func() {
			if err != nil {
				del := func() { s.connections.Delete(eui) }
				if expiration := s.config.ConnectionErrorExpires; expiration != 0 {
					time.AfterFunc(expiration, del)
				} else {
					del()
				}
			}
			cs.io, cs.ioErr = conn, err
			close(cs.ioWait)
		}()
		ids := &ttnpb.GatewayIdentifiers{Eui: eui.Bytes()}
		ctx, ids, err = s.server.FillGatewayContext(ctx, ids)
		if err != nil {
			return nil, err
		}
		uid := unique.ID(ctx, ids)
		ctx = log.NewContextWithField(ctx, "gateway_uid", uid)
		ctx = rights.NewContext(ctx, &rights.Rights{
			GatewayRights: *rights.NewMap(map[string]*ttnpb.Rights{
				uid: {
					Rights: []ttnpb.Right{ttnpb.Right_RIGHT_GATEWAY_LINK},
				},
			}),
		})

		streamActive := cs.createStreamActive(s.config.ConnectionExpires, s.config.DownlinkPathExpires)
		conn, err = s.server.Connect(ctx, s, ids, &ttnpb.GatewayRemoteAddress{
			Ip: addr.IP.String(),
		}, io.WithStreamActive(streamActive))
		if err != nil {
			return nil, err
		}
	} else {
		select {
		case <-cs.ioWait:
		default:
			return nil, errConnectionNotReady.New()
		}
		if cs.ioErr != nil {
			return nil, cs.ioErr
		}
		// The connection may be disconnected and is awaiting garbage collection, see gc().
		// The connection cannot be deleted from the map at this point, because before that, the downlink tasks must be
		// awaited, which is not desirable here in the hot path.
		if err := cs.io.Context().Err(); err != nil {
			return nil, err
		}
	}
	return cs, nil
}

func (s *srv) handleUp(ctx context.Context, st *state, packet encoding.Packet) error {
	logger := log.FromContext(ctx)
	md := encoding.UpstreamMetadata{
		ID: st.io.Gateway().GetIds(),
		IP: packet.GatewayAddr.IP.String(),
	}

	now := time.Now()
	switch packet.PacketType {
	case encoding.PullData:
		atomic.StoreInt64(&st.lastSeenPull, now.UnixNano())
		st.lastDownlinkPath.Store(&downlinkPath{
			addr:    *packet.GatewayAddr,
			version: packet.ProtocolVersion,
		})
		st.startHandleDownMu.RLock()
		st.startHandleDown.Do(func() {
			st.downlinkTaskDone.Add(1)
			go func() {
				defer st.downlinkTaskDone.Done()
				if err := s.handleDown(ctx, st); err != nil && !errors.Is(err, errDownlinkPathExpired) {
					logger.WithError(err).Warn("Failed to handle downstream packet")
				}
			}()
		})
		st.startHandleDownMu.RUnlock()

	case encoding.PushData:
		atomic.StoreInt64(&st.lastSeenPush, now.UnixNano())
		if len(packet.Data.RxPacket) > 0 {
			var timestamp uint32
			for _, pkt := range packet.Data.RxPacket {
				if pkt.Tmst > timestamp {
					timestamp = pkt.Tmst
				}
			}
			st.clockMu.Lock()
			st.clock.Sync(timestamp, now)
			st.clockMu.Unlock()
		}
		msg, err := encoding.ToGatewayUp(*packet.Data, md)
		if err != nil {
			logger.WithError(err).Warn("Failed to unmarshal packet")
			return err
		}
		for _, up := range io.UniqueUplinkMessagesByRSSI(msg.UplinkMessages) {
			up.ReceivedAt = timestamppb.New(packet.ReceivedAt)
			if err := st.io.HandleUp(up, nil); err != nil {
				logger.WithError(err).Warn("Failed to handle uplink message")
			}
		}
		if msg.GatewayStatus != nil {
			if err := st.io.HandleStatus(msg.GatewayStatus); err != nil {
				logger.WithError(err).Warn("Failed to handle status message")
			}
		}

	case encoding.TxAck:
		atomic.StoreInt64(&st.lastSeenPull, now.UnixNano())
		if atomic.CompareAndSwapUint32(&st.receivedTxAck, 0, 1) {
			logger.Debug("Received Tx acknowledgment, JIT queue supported")
		}
		var msg *ttnpb.GatewayUp
		if packet.Data.TxPacketAck != nil {
			var err error
			msg, err = encoding.ToGatewayUp(*packet.Data, md)
			if err != nil {
				logger.WithError(err).Warn("Failed to unmarshal packet")
				return err
			}
		} else {
			msg = &ttnpb.GatewayUp{
				TxAcknowledgment: &ttnpb.TxAcknowledgment{
					Result: ttnpb.TxAcknowledgment_SUCCESS,
				},
			}
		}
		var rtt *time.Duration
		if downlink, delta, ok := st.tokens.Get(binary.BigEndian.Uint16(packet.Token[:]), packet.ReceivedAt); ok {
			msg.TxAcknowledgment.DownlinkMessage = downlink
			msg.TxAcknowledgment.CorrelationIds = downlink.CorrelationIds
			rtt = &delta
		}
		if err := st.io.HandleTxAck(msg.TxAcknowledgment); err != nil {
			logger.WithError(err).Warn("Failed to handle Tx acknowledgment")
		}
		// Kerlink gateways send the Tx acknowledgment at transmission time instead of immediately, so the
		// time between the downlink and its acknowledgment is not a round-trip time.
		if rtt != nil && !io.IsKerlinkEUI(*packet.GatewayEUI) {
			st.io.RecordRTT(*rtt, packet.ReceivedAt)
		}
		// TODO: Send event to NS (https://github.com/TheThingsNetwork/lorawan-stack/issues/76)
	}

	return nil
}

var (
	errClaimDownlinkFailed = errors.DefineUnavailable("downlink_claim", "claim downlink")
	errDownlinkPathExpired = errors.DefineAborted("downlink_path_expired", "downlink path expired")
)

func (s *srv) handleDown(ctx context.Context, st *state) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer func() {
		st.lastDownlinkPath.Store(nil)
		st.startHandleDownMu.Lock()
		st.startHandleDown = &sync.Once{}
		st.startHandleDownMu.Unlock()
	}()
	logger := log.FromContext(ctx)
	if err := s.server.ClaimDownlink(ctx, st.io.Gateway().GetIds()); err != nil {
		logger.WithError(err).Error("Failed to claim downlink path")
		return errClaimDownlinkFailed.WithCause(err)
	}
	logger.Info("Downlink path claimed")
	defer func() {
		ctx := s.server.FromRequestContext(ctx)
		if err := s.server.UnclaimDownlink(ctx, st.io.Gateway().GetIds()); err != nil {
			logger.WithError(err).Error("Failed to unclaim downlink path")
			return
		}
		logger.Info("Downlink path unclaimed")
	}()
	healthCheck := time.NewTicker(s.config.DownlinkPathExpires / 2)
	defer healthCheck.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-st.io.Context().Done():
			return st.io.Context().Err()
		case down := <-st.io.Down():
			tx, err := encoding.FromDownlinkMessage(down)
			if err != nil {
				logger.WithError(err).Warn("Failed to marshal downlink message")
				// TODO: Report to Network Server: https://github.com/TheThingsNetwork/lorawan-stack/issues/76
				break
			}
			concentratorTime, err := encoding.ConcentratorTimestampFromDownlinkMessage(down)
			if err != nil {
				logger.WithError(err).Warn("Failed to get concentrator timestamp from downlink message")
				break
			}
			downlinkPath := st.lastDownlinkPath.Load()
			if downlinkPath == nil {
				logger.Debug("Received downlink message without an active downlink path")
				break
			}
			logger := logger.WithField("remote_addr", downlinkPath.addr.String())
			packet := encoding.Packet{
				GatewayAddr:     &downlinkPath.addr,
				ProtocolVersion: downlinkPath.version,
				PacketType:      encoding.PullResp,
				Data: &encoding.Data{
					TxPacket: tx,
				},
			}
			write := func() {
				logger.Debug("Write downlink message")
				token := st.tokens.Next(down, time.Now())
				packet.Token = [2]byte(binary.BigEndian.AppendUint16(nil, token))
				if err := s.write(packet); err != nil {
					logger.WithError(err).Warn("Failed to write downlink message")
					// TODO: Report to Network Server: https://github.com/TheThingsNetwork/lorawan-stack/issues/76
				}
			}

			canImmediate := atomic.LoadUint32(&st.receivedTxAck) == 1
			forceLate := st.io.Gateway().ScheduleDownlinkLate
			if canImmediate && !forceLate {
				write()
				break
			}

			st.clockMu.RLock()
			if !st.clock.IsSynced() {
				st.clockMu.RUnlock()
				logger.Warn("Schedule late forced but no gateway clock available")
				write()
				break
			}
			serverTime := st.clock.ToServerTime(scheduling.ConcentratorTime(concentratorTime))
			st.clockMu.RUnlock()
			writeDelay := time.Until(serverTime.Add(-s.config.ScheduleLateTime))
			registerSchedulingDelay(ctx, writeDelay)

			// A write scheduled beyond MaxScheduleAhead will never be accepted, so discard it.
			if writeDelay > scheduling.MaxScheduleAhead {
				logger.WithField("duration", writeDelay).Info("Scheduling delay exceeds maximum; dropping downlink")
				registerScheduleDelayDropped(ctx)
				break
			}

			logger.WithField("duration", writeDelay).Debug("Wait to schedule downlink message late")
			registerPendingDownlinkAdded(ctx)
			go func() {
				defer registerPendingDownlinkRemoved(ctx)
				timer := time.NewTimer(writeDelay)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return
				case <-st.io.Context().Done():
					return
				case <-timer.C:
					write()
				}
			}()
		case <-healthCheck.C:
			if st.isPullPathActive(s.config.DownlinkPathExpires) {
				break
			}
			logger.Debug("Downlink path expired")
			return errDownlinkPathExpired.New()
		}
	}
}

func (s *srv) write(packet encoding.Packet) error {
	buf, err := packet.MarshalBinary()
	if err != nil {
		return err
	}
	_, err = s.conn.WriteToUDP(buf, packet.GatewayAddr)
	return err
}

func (s *srv) writeAckFor(packet encoding.Packet) error {
	ack, err := packet.BuildAck()
	if err != nil {
		return err
	}
	buf, err := ack.MarshalBinary()
	if err != nil {
		return err
	}
	_, err = s.conn.WriteToUDP(buf, packet.GatewayAddr)
	return err
}

var errConnectionExpired = errors.Define("connection_expired", "connection expired")

func (s *srv) gc() {
	logger := log.FromContext(s.ctx)
	connectionsTicker := time.NewTicker(s.config.ConnectionExpires / 2)
	for {
		select {
		case <-s.ctx.Done():
			connectionsTicker.Stop()
			return
		case <-connectionsTicker.C:
			s.connections.Range(func(k, v any) bool {
				logger := logger.WithField("gateway_eui", k.(types.EUI64))
				st := v.(*state)
				select {
				case <-st.ioWait:
				default:
					return true
				}
				if st.ioErr != nil {
					return true
				}
				select {
				case <-st.io.Context().Done():
					logger.Debug("Connection context done")
					st.downlinkTaskDone.Wait()
					s.connections.Delete(k)
				default:
					if st.isAnyPathActive(s.config.ConnectionExpires) {
						break
					}
					logger.Debug("Connection expired")
					st.io.Disconnect(errConnectionExpired.New())
					st.downlinkTaskDone.Wait()
					s.connections.Delete(k)
				}
				return true
			})
		}
	}
}

type downlinkPath struct {
	addr    net.UDPAddr
	version encoding.ProtocolVersion
}

type state struct {
	// Align for sync/atomic, timestamps are Unix ns.
	lastSeenPull  int64
	lastSeenPush  int64
	receivedTxAck uint32

	ioWait chan struct{}
	io     *io.Connection
	ioErr  error

	clock   scheduling.RolloverClock
	clockMu sync.RWMutex

	downlinkTaskDone  *sync.WaitGroup
	lastDownlinkPath  atomic.Pointer[downlinkPath]
	startHandleDown   *sync.Once
	startHandleDownMu sync.RWMutex

	tokens io.DownlinkTokens
}

func (st *state) isPullPathActive(timeout time.Duration) bool {
	lastSeenPull := time.Unix(0, atomic.LoadInt64(&st.lastSeenPull))
	return time.Since(lastSeenPull) <= timeout
}

func (st *state) isPushPathActive(timeout time.Duration) bool {
	lastSeenPush := time.Unix(0, atomic.LoadInt64(&st.lastSeenPush))
	return time.Since(lastSeenPush) <= timeout
}

func (st *state) isAnyPathActive(timeout time.Duration) bool {
	return st.isPullPathActive(timeout) || st.isPushPathActive(timeout)
}

func (st *state) createStreamActive(pushTimeout, pullTimeout time.Duration) func(io.MessageStream) bool {
	return func(stream io.MessageStream) bool {
		switch stream {
		case io.UplinkStream, io.StatusStream:
			return st.isPushPathActive(pushTimeout)
		case io.DownlinkStream, io.TxAckStream, io.RTTStream:
			return st.isPullPathActive(pullTimeout)
		default:
			panic("unknown stream")
		}
	}
}
