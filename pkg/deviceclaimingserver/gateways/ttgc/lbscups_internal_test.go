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

package ttgc

import (
	"testing"

	"github.com/smarty/assertions"
	"go.thethings.network/lorawan-stack/v3/pkg/types"
	"go.thethings.network/lorawan-stack/v3/pkg/util/test/assertions/should"
)

func TestLBSLNSAddress(t *testing.T) {
	t.Parallel()

	var (
		ttigEUI     = types.EUI64{0x58, 0xA0, 0xCB, 0xFF, 0xFE, 0x80, 0x00, 0x01}
		ttigProEUI  = types.EUI64{0xEC, 0x65, 0x6E, 0xFF, 0xFE, 0x00, 0x00, 0x01}
		sameOUIEUI  = types.EUI64{0x58, 0xA0, 0xCB, 0xFF, 0xFE, 0x90, 0x00, 0x00}
		defaultPort = "8887"
	)

	for _, tc := range []struct {
		Name           string
		EUI            types.EUI64
		ClusterAddress string
		Expected       string
	}{
		{
			Name:           "TTIG",
			EUI:            ttigEUI,
			ClusterAddress: "test.example.com",
			Expected:       "test.example.com:8890",
		},
		{
			Name:           "TTIG/ClusterAddressWithPort",
			EUI:            ttigEUI,
			ClusterAddress: "test.example.com:8884",
			Expected:       "test.example.com:8890",
		},
		{
			Name:           "Other",
			EUI:            ttigProEUI,
			ClusterAddress: "test.example.com",
			Expected:       "test.example.com:8887",
		},
		{
			Name:           "Other/ClusterAddressWithPort",
			EUI:            ttigProEUI,
			ClusterAddress: "test.example.com:8884",
			Expected:       "test.example.com:8887",
		},
		{
			Name:           "Other/SameOUIOutsideTTIGPrefix",
			EUI:            sameOUIEUI,
			ClusterAddress: "test.example.com",
			Expected:       "test.example.com:8887",
		},
	} {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			a := assertions.New(t)
			a.So(lbsLNSAddress(tc.EUI, tc.ClusterAddress, defaultPort), should.Equal, tc.Expected)
		})
	}
}
