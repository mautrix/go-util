// Copyright (c) 2026 Tulir Asokan
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package exmaps

func FirstKey[K comparable, V any](m map[K]V) (first K) {
	for first = range m {
		break
	}
	return
}
func FirstValue[K comparable, V any](m map[K]V) (first V) {
	for _, first = range m {
		break
	}
	return
}

func FirstEntry[K comparable, V any](m map[K]V) (key K, value V) {
	for key, value = range m {
		break
	}
	return
}
