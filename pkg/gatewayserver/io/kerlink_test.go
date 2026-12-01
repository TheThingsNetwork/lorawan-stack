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

package io_test

import (
	"testing"

	"github.com/smarty/assertions"
	"go.thethings.network/lorawan-stack/v3/pkg/gatewayserver/io"
	"go.thethings.network/lorawan-stack/v3/pkg/types"
	"go.thethings.network/lorawan-stack/v3/pkg/util/test/assertions/should"
)

func TestIsKerlinkEUI(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		Name     string
		EUI      types.EUI64
		Expected bool
	}{
		{
			Name:     "7076FF",
			EUI:      types.EUI64{0x70, 0x76, 0xff, 0x00, 0x56, 0x07, 0x01, 0x02},
			Expected: true,
		},
		{
			Name:     "7276FF",
			EUI:      types.EUI64{0x72, 0x76, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
			Expected: true,
		},
		{
			Name: "7176FF",
			EUI:  types.EUI64{0x71, 0x76, 0xff, 0x00, 0x56, 0x07, 0x01, 0x02},
		},
		{
			Name: "7076FE",
			EUI:  types.EUI64{0x70, 0x76, 0xfe, 0x00, 0x56, 0x07, 0x01, 0x02},
		},
		{
			Name: "PrefixNotAtStart",
			EUI:  types.EUI64{0x00, 0x70, 0x76, 0xff, 0x56, 0x07, 0x01, 0x02},
		},
		{
			Name: "Zero",
		},
	} {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			a := assertions.New(t)
			a.So(io.IsKerlinkEUI(tc.EUI), should.Equal, tc.Expected)
		})
	}
}
