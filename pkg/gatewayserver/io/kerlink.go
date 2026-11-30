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

package io

import "go.thethings.network/lorawan-stack/v3/pkg/types"

// kerlinkEUIPrefixes are the gateway EUI prefixes that are assigned to Kerlink gateways.
var kerlinkEUIPrefixes = [...]types.EUI64Prefix{
	{EUI64: types.EUI64{0x70, 0x76, 0xff}, Length: 24},
	{EUI64: types.EUI64{0x72, 0x76, 0xff}, Length: 24},
}

// IsKerlinkEUI returns whether the EUI belongs to a Kerlink gateway.
func IsKerlinkEUI(eui types.EUI64) bool {
	for _, prefix := range kerlinkEUIPrefixes {
		if prefix.Matches(eui) {
			return true
		}
	}
	return false
}
