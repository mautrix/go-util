// Copyright (C) 2026 Nick Mills-Barrett
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build go1.27

package exjsontext

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"iter"
)

var ErrValueOverread = errors.New("read past the end of the member value")

// Members reads the object at the decoder's position and yields each member
// name with the decoder positioned at its value. The loop body may read the
// whole value, part of it or none of it: whatever is left of the value is
// skipped before the next name is read. Reading past the value is an error.
// A non-nil error is yielded once and ends the iteration.
func Members(dec *jsontext.Decoder) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		if err := expect(dec, jsontext.KindBeginObject); err != nil {
			yield("", err)
			return
		}
		depth := dec.StackDepth()
		_, parentLength := dec.StackIndex(depth - 1)
		for dec.PeekKind() != jsontext.KindEndObject {
			tok, err := dec.ReadToken()
			if err != nil {
				yield("", err)
				return
			}
			_, nameLength := dec.StackIndex(depth)
			if !yield(tok.String(), nil) {
				return
			}
			if err = finishValue(dec, depth, parentLength, nameLength); err != nil {
				yield("", err)
				return
			}
		}
		if err := expect(dec, jsontext.KindEndObject); err != nil {
			yield("", err)
		}
	}
}

func finishValue(dec *jsontext.Decoder, depth int, parentLength, nameLength int64) error {
	for dec.StackDepth() > depth {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
	}
	if _, length := dec.StackIndex(depth - 1); dec.StackDepth() < depth || length != parentLength {
		return ErrValueOverread
	}
	switch _, length := dec.StackIndex(depth); length {
	case nameLength:
		return dec.SkipValue()
	case nameLength + 1:
		return nil
	default:
		return ErrValueOverread
	}
}

func expect(dec *jsontext.Decoder, kind jsontext.Kind) error {
	tok, err := dec.ReadToken()
	if err != nil {
		return err
	} else if tok.Kind() != kind {
		return fmt.Errorf("expected %v, got %v at offset %d", kind, tok.Kind(), dec.InputOffset())
	}
	return nil
}
