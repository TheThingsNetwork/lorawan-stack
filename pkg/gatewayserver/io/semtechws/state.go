// Copyright © 2021 The Things Network Foundation, The Things Industries B.V.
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

package semtechws

import (
	"context"
)

// state represents the LBS session state.
type state struct {
	ID       *int32
	Extended bool
	TimeSync *bool
	PingRTT  *bool
}

// updateState updates the session state.
func updateState(ctx context.Context, f func(*state)) {
	session := SessionFromContext(ctx)
	session.DataMu.Lock()
	defer session.DataMu.Unlock()
	st, ok := session.Data.(*state)
	if !ok {
		st = &state{}
		session.Data = st
	}
	f(st)
}

// GetState returns the session state.
func getState(ctx context.Context, f func(*state) any) any {
	session := SessionFromContext(ctx)
	session.DataMu.RLock()
	defer session.DataMu.RUnlock()
	st, ok := session.Data.(*state)
	if !ok {
		return nil
	}
	return f(st)
}

// UpdateSessionID updates the session ID.
// Prefer UpdateSessionXTime when the XTime reported by the gateway is available.
func UpdateSessionID(ctx context.Context, id int32) {
	updateState(ctx, func(st *state) {
		st.ID = &id
		st.Extended = IsExtendedXTimeSession(id)
	})
}

// UpdateSessionXTime updates the session ID and whether the gateway extends the 32-bit
// concentrator timestamp in the XTime, based on the latest XTime reported by the gateway.
// See IsExtendedXTime.
func UpdateSessionXTime(ctx context.Context, xTime int64) {
	id := SessionIDFromXTime(xTime)
	updateState(ctx, func(st *state) {
		st.ID = &id
		st.Extended = IsExtendedXTime(xTime)
	})
}

// UpdateSessionTimeSync updates the session time sync.
func UpdateSessionTimeSync(ctx context.Context, b bool) {
	updateState(ctx, func(st *state) {
		st.TimeSync = &b
	})
}

// GetSessionID returns the session ID.
func GetSessionID(ctx context.Context) (int32, bool) {
	i, ok := getState(ctx, func(st *state) any {
		if st.ID != nil {
			return *st.ID
		}
		return nil
	}).(int32)
	return i, ok
}

// GetSessionExtendedXTime returns whether the gateway extends the 32-bit concentrator
// timestamp in the XTime, based on the latest XTime reported by the gateway.
func GetSessionExtendedXTime(ctx context.Context) bool {
	b, ok := getState(ctx, func(st *state) any {
		return st.Extended
	}).(bool)
	return ok && b
}

// GetSessionTimeSync returns the session time sync.
func GetSessionTimeSync(ctx context.Context) (enabled bool, ok bool) {
	d, ok := getState(ctx, func(st *state) any {
		if st.TimeSync != nil {
			return *st.TimeSync
		}
		return nil
	}).(bool)
	return d, ok
}

// UpdateSessionPingRTT updates whether round-trip times are measured using WebSocket ping-pong.
func UpdateSessionPingRTT(ctx context.Context, b bool) {
	updateState(ctx, func(st *state) {
		st.PingRTT = &b
	})
}

// GetSessionPingRTT returns whether round-trip times are measured using WebSocket ping-pong.
func GetSessionPingRTT(ctx context.Context) (enabled bool, ok bool) {
	d, ok := getState(ctx, func(st *state) any {
		if st.PingRTT != nil {
			return *st.PingRTT
		}
		return nil
	}).(bool)
	return d, ok
}
