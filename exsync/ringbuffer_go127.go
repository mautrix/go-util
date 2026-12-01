// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build go1.27

package exsync

import (
	"errors"
)

func (rb *RingBuffer[Key, Value]) Map[Output any](callback func(key Key, val Value) (Output, error)) ([]Output, error) {
	rb.lock.RLock()
	defer rb.lock.RUnlock()
	output := make([]Output, 0, rb.size)
	err := rb.unlockedIter(func(key Key, val Value) error {
		item, err := callback(key, val)
		if err != nil {
			if errors.Is(err, SkipItem) {
				return nil
			}
			return err
		}
		output = append(output, item)
		return nil
	})
	return output, err
}

func MapRingBuffer[Key comparable, Value, Output any](rb *RingBuffer[Key, Value], callback func(key Key, val Value) (Output, error)) ([]Output, error) {
	return rb.Map(callback)
}
