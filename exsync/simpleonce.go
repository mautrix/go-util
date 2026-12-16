// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package exsync

import (
	"sync/atomic"
)

// SimpleOnceFunc is a simpler version of [sync.OnceFunc] that doesn't wait for the function to finish executing.
// It's meant for things like unlocking a mutex exactly once, where waiting for Unlock to return isn't relevant.
func SimpleOnceFunc(fn func()) func() {
	var done atomic.Bool

	return func() {
		if done.Swap(true) {
			return
		}
		fn()
	}
}
