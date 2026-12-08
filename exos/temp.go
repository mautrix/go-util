// Copyright (c) 2027 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package exos

import (
	"os"
)

type CreateTempFunc func(reason string) (f *os.File, cleanup func(), err error)

func CreateTemp(reason string) (f *os.File, cleanup func(), err error) {
	f, err = os.CreateTemp("", reason+"-*")
	cleanup = func() {
		if f != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}
	return
}
