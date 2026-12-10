// Copyright © 2026 The Things Network Foundation, The Things Industries B.V.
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

package ttgc_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	northboundv1 "go.thethings.industries/pkg/api/gen/tti/gateway/controller/northbound/v1"
	"go.thethings.network/lorawan-stack/v3/pkg/cluster"
	"go.thethings.network/lorawan-stack/v3/pkg/config/tlsconfig"
	"go.thethings.network/lorawan-stack/v3/pkg/deviceclaimingserver/gateways/ttgc"
	"go.thethings.network/lorawan-stack/v3/pkg/errors"
	ttgcclient "go.thethings.network/lorawan-stack/v3/pkg/ttgc"
	"go.thethings.network/lorawan-stack/v3/pkg/ttnpb"
	"go.thethings.network/lorawan-stack/v3/pkg/types"
	"go.thethings.network/lorawan-stack/v3/pkg/util/test"
	"go.thethings.network/lorawan-stack/v3/pkg/util/test/assertions/should"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

const (
	eventGatewayServerTLS = "gateway_server_tls"
	eventClaim            = "claim"
	eventUnclaim          = "unclaim"
	eventCreateProfile    = "create_profile"
	eventUpdateGateway    = "update_gateway"
)

// eventLog records the order in which the test servers are called.
type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *eventLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

// mockComponent implements the component that the TTGC upstream needs.
type mockComponent struct {
	rootCAs *x509.CertPool
}

func (*mockComponent) GetTLSConfig(context.Context) tlsconfig.Config {
	return tlsconfig.Config{}
}

func (c *mockComponent) GetTLSClientConfig(context.Context, ...tlsconfig.Option) (*tls.Config, error) {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    c.rootCAs.Clone(),
	}, nil
}

func (*mockComponent) GetPeerConn(
	context.Context, ttnpb.ClusterRole, cluster.EntityIdentifiers,
) (*grpc.ClientConn, error) {
	return nil, errors.New("not implemented")
}

func (*mockComponent) AllowInsecureForCredentials() bool {
	return true
}

// mockGatewayService is the TTGC gateway service.
type mockGatewayService struct {
	northboundv1.UnimplementedGatewayServiceServer
	log *eventLog

	mu       sync.Mutex
	claimReq *northboundv1.GatewayServiceClaimRequest
}

func (s *mockGatewayService) Claim(
	_ context.Context, req *northboundv1.GatewayServiceClaimRequest,
) (*northboundv1.GatewayServiceClaimResponse, error) {
	s.log.add(eventClaim)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.claimReq = req
	return &northboundv1.GatewayServiceClaimResponse{}, nil
}

func (s *mockGatewayService) Unclaim(
	context.Context, *northboundv1.GatewayServiceUnclaimRequest,
) (*northboundv1.GatewayServiceUnclaimResponse, error) {
	s.log.add(eventUnclaim)
	return &northboundv1.GatewayServiceUnclaimResponse{}, nil
}

func (s *mockGatewayService) Update(
	context.Context, *northboundv1.GatewayServiceUpdateRequest,
) (*northboundv1.GatewayServiceUpdateResponse, error) {
	s.log.add(eventUpdateGateway)
	return &northboundv1.GatewayServiceUpdateResponse{}, nil
}

// mockProfileService is the TTGC LoRa Packet Forwarder profile service.
type mockProfileService struct {
	northboundv1.UnimplementedLoraPacketForwarderProfileServiceServer
	log *eventLog

	mu      sync.Mutex
	profile *northboundv1.LoraPacketForwarderProfile
}

func (*mockProfileService) GetByName(
	context.Context, *northboundv1.LoraPacketForwarderProfileServiceGetByNameRequest,
) (*northboundv1.LoraPacketForwarderProfileServiceGetByNameResponse, error) {
	return nil, status.Error(codes.NotFound, "profile not found")
}

func (s *mockProfileService) Create(
	_ context.Context, req *northboundv1.LoraPacketForwarderProfileServiceCreateRequest,
) (*northboundv1.LoraPacketForwarderProfileServiceCreateResponse, error) {
	s.log.add(eventCreateProfile)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profile = req.LoraPacketForwarderProfile
	return &northboundv1.LoraPacketForwarderProfileServiceCreateResponse{
		ProfileId: []byte{0x01},
	}, nil
}

// newServerCertificate returns a self-signed TLS server certificate for the loopback address.
func newServerCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatalf("Failed to generate serial number: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Test Root CA " + serial.String()},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("Failed to create certificate: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("Failed to parse certificate: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
		Leaf:        leaf,
	}
}

// startGatewayServer starts a TLS server that presents the given certificate and returns its port.
func startGatewayServer(t *testing.T, cert tls.Certificate, log *eventLog) uint16 {
	t.Helper()
	lis, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			log.add(eventGatewayServerTLS)
			return nil, nil //nolint:nilnil
		},
		Certificates: []tls.Certificate{cert},
	})
	if err != nil {
		t.Fatalf("Failed to listen: %v", err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.(*tls.Conn).HandshakeContext(t.Context()) //nolint:revive
			}()
		}
	}()
	return uint16(lis.Addr().(*net.TCPAddr).Port) //nolint:gosec,revive
}

// closedPort returns a loopback port on which no server is listening.
func closedPort(t *testing.T) uint16 {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Failed to listen: %v", err)
	}
	port := uint16(lis.Addr().(*net.TCPAddr).Port) //nolint:gosec,revive
	_ = lis.Close()
	return port
}

func TestClaimLBSGateway(t *testing.T) {
	t.Parallel()

	var (
		gatewayEUI = types.EUI64{0xEC, 0x65, 0x6E, 0xFF, 0xFE, 0x00, 0x00, 0x01}
		gatewayIDs = &ttnpb.GatewayIdentifiers{
			GatewayId: "test-gateway",
			Eui:       gatewayEUI.Bytes(),
		}
	)

	for _, tc := range []struct {
		Name string
		// LNSPort returns the LNS port of the Gateway Server. The trusted certificate is trusted by the component.
		LNSPort        func(t *testing.T, trusted tls.Certificate, log *eventLog) uint16
		ErrorAssertion func(error) bool
		ExpectedEvents []string
	}{
		{
			Name: "Success",
			LNSPort: func(t *testing.T, trusted tls.Certificate, log *eventLog) uint16 {
				t.Helper()
				return startGatewayServer(t, trusted, log)
			},
			ExpectedEvents: []string{eventClaim, eventGatewayServerTLS, eventCreateProfile, eventUpdateGateway},
		},
		{
			Name: "GatewayServerUnreachable",
			LNSPort: func(t *testing.T, _ tls.Certificate, _ *eventLog) uint16 {
				t.Helper()
				return closedPort(t)
			},
			ErrorAssertion: errors.IsAborted,
			ExpectedEvents: []string{eventClaim, eventUnclaim},
		},
		{
			Name: "GatewayServerUntrusted",
			LNSPort: func(t *testing.T, _ tls.Certificate, log *eventLog) uint16 {
				t.Helper()
				return startGatewayServer(t, newServerCertificate(t), log)
			},
			ErrorAssertion: errors.IsAborted,
			ExpectedEvents: []string{eventClaim, eventGatewayServerTLS, eventUnclaim},
		},
	} {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			a, ctx := test.New(t)

			var (
				log         = &eventLog{}
				trustedCert = newServerCertificate(t)
				rootCAs     = x509.NewCertPool()
				gtwService  = &mockGatewayService{log: log}
				pfService   = &mockProfileService{log: log}
			)
			rootCAs.AddCert(trustedCert.Leaf)

			// Start The Things Gateway Controller.
			lis, err := net.Listen("tcp", "127.0.0.1:0")
			if !a.So(err, should.BeNil) {
				t.FailNow()
			}
			srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
				MinVersion:   tls.VersionTLS12,
				Certificates: []tls.Certificate{trustedCert},
			})))
			northboundv1.RegisterGatewayServiceServer(srv, gtwService)
			northboundv1.RegisterLoraPacketForwarderProfileServiceServer(srv, pfService)
			go srv.Serve(lis) //nolint:errcheck
			t.Cleanup(srv.Stop)

			lnsPort := tc.LNSPort(t, trustedCert, log)
			upstream, err := ttgc.New(ctx, &mockComponent{rootCAs: rootCAs}, ttgcclient.Config{
				Enabled: true,
				Address: lis.Addr().String(),
				Domain:  "test.example.com",
				TLS: tlsconfig.ClientAuth{
					Source:      "file",
					Certificate: "../testdata/client.pem",
					Key:         "../testdata/client-key.pem",
				},
				LBSCUPS: ttgcclient.LBSCUPSConfig{
					LNSPort: lnsPort,
				},
			})
			if !a.So(err, should.BeNil) {
				t.FailNow()
			}

			err = upstream.ClaimLBSGateway(ctx, gatewayIDs, "owner-token", "lns-key", "127.0.0.1")
			if tc.ErrorAssertion != nil {
				// The owner token is verified by claiming before connecting to the Gateway Server. The gateway is
				// unclaimed when the root CA of the Gateway Server cannot be resolved.
				a.So(tc.ErrorAssertion(err), should.BeTrue)
				a.So(log.list(), should.Resemble, tc.ExpectedEvents)
				return
			}
			if !a.So(err, should.BeNil) {
				t.FailNow()
			}
			a.So(log.list(), should.Resemble, tc.ExpectedEvents)

			gtwService.mu.Lock()
			claimReq := gtwService.claimReq
			gtwService.mu.Unlock()
			a.So(claimReq.GatewayId, should.Equal, gatewayEUI.MarshalNumber())
			a.So(claimReq.OwnerToken, should.Equal, "owner-token")
			a.So(claimReq.GatewayToken, should.Resemble, []byte("lns-key"))

			pfService.mu.Lock()
			profile := pfService.profile
			pfService.mu.Unlock()
			a.So(profile.Address, should.Equal, net.JoinHostPort("127.0.0.1", strconv.Itoa(int(lnsPort))))
			a.So(profile.RootCa, should.Resemble, trustedCert.Leaf.Raw)
		})
	}
}
