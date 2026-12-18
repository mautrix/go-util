// Copyright (C) 2026 Nick Mills-Barrett
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build go1.27

package exjsontext

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
)

var ErrEmptyPath = errors.New("path must have at least one name")

// PathWriter writes values at nested object paths into the object the encoder
// is currently inside, opening and closing the intermediate objects as the
// path changes. Writes that share a parent must be adjacent, as a parent that
// has been closed can't be reopened.
type PathWriter struct {
	enc  *jsontext.Encoder
	open []string
}

func NewPathWriter(enc *jsontext.Encoder) *PathWriter {
	return &PathWriter{enc: enc}
}

// Write marshals value with [json.MarshalEncode], so the encoder's options
// apply, and a [jsontext.Value] is written as-is.
func (pw *PathWriter) Write(path []string, value any, opts ...json.Options) error {
	if len(path) == 0 {
		return ErrEmptyPath
	}
	parents, name := path[:len(path)-1], path[len(path)-1]
	common := 0
	for common < len(pw.open) && common < len(parents) && pw.open[common] == parents[common] {
		common++
	}
	if err := pw.closeTo(common); err != nil {
		return err
	}
	for _, parent := range parents[common:] {
		if err := pw.enc.WriteToken(jsontext.String(parent)); err != nil {
			return err
		} else if err = pw.enc.WriteToken(jsontext.BeginObject); err != nil {
			return err
		}
		pw.open = append(pw.open, parent)
	}
	if err := pw.enc.WriteToken(jsontext.String(name)); err != nil {
		return err
	}
	return json.MarshalEncode(pw.enc, value, opts...)
}

func (pw *PathWriter) closeTo(depth int) error {
	for len(pw.open) > depth {
		if err := pw.enc.WriteToken(jsontext.EndObject); err != nil {
			return err
		}
		pw.open = slices.Delete(pw.open, len(pw.open)-1, len(pw.open))
	}
	return nil
}

// Close closes the objects opened by Write, leaving the encoder in the object
// it was in when the PathWriter was created.
func (pw *PathWriter) Close() error {
	return pw.closeTo(0)
}
