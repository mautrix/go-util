// Copyright (C) 2026 Nick Mills-Barrett
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build go1.27

package exjsontext

import (
	"bytes"
	"encoding/json/jsontext"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMembersSkipsUnreadRemainders(t *testing.T) {
	dec := jsontext.NewDecoder(strings.NewReader(`{
		"skipped": {"a": [1, 2, {"b": 3}]},
		"partial": {"first": 1, "second": {"deep": true}},
		"nested": {"x": {"y": 1}, "z": 2},
		"read": "value"
	}`))
	var got []string
	for name, err := range Members(dec) {
		require.NoError(t, err)
		got = append(got, name)
		switch name {
		case "partial":
			_, err = dec.ReadToken()
			require.NoError(t, err)
			_, err = dec.ReadToken()
			require.NoError(t, err)
		case "nested":
			for inner, err := range Members(dec) {
				require.NoError(t, err)
				got = append(got, name+"."+inner)
			}
		case "read":
			val, err := dec.ReadValue()
			require.NoError(t, err)
			assert.Equal(t, `"value"`, string(val))
		}
	}
	assert.Equal(t, []string{"skipped", "partial", "nested", "nested.x", "nested.z", "read"}, got)
}

func TestMembersEdgeCases(t *testing.T) {
	readTokens := func(n int) func(*jsontext.Decoder) {
		return func(dec *jsontext.Decoder) {
			for range n {
				_, _ = dec.ReadToken()
			}
		}
	}
	tests := []struct {
		name    string
		input   string
		prefix  int
		body    func(*jsontext.Decoder)
		stop    bool
		names   []string
		wantErr error
		anyErr  bool
	}{
		{name: "empty object", input: `{}`},
		{name: "early break", input: `{"a": 1, "b": 2}`, stop: true, names: []string{"a"}},
		{name: "truncated", input: `{"a": 1, "b": `, names: []string{"a", "b"}, anyErr: true},
		{name: "malformed", input: `{"a": 1 "b": 2}`, names: []string{"a"}, anyErr: true},
		{name: "not an object", input: `[1]`, anyErr: true},
		{name: "overread into next member", input: `{"a": 1, "b": 2}`, body: readTokens(2), names: []string{"a"}, wantErr: ErrValueOverread},
		{name: "overread into sibling object", input: `[{"a": 1}, {"x": 2, "y": 3}]`, prefix: 1, body: readTokens(4), names: []string{"a"}, wantErr: ErrValueOverread},
		{name: "overread into next top-level value", input: `{"a": 1} {"b": 2, "c": 3}`, body: readTokens(4), names: []string{"a"}, wantErr: ErrValueOverread},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dec := jsontext.NewDecoder(strings.NewReader(tc.input))
			readTokens(tc.prefix)(dec)
			var names []string
			var errs []error
			for name, err := range Members(dec) {
				if err != nil {
					errs = append(errs, err)
					continue
				}
				names = append(names, name)
				if tc.body != nil {
					tc.body(dec)
				}
				if tc.stop {
					break
				}
			}
			assert.Equal(t, tc.names, names)
			switch {
			case tc.wantErr != nil:
				require.Len(t, errs, 1)
				assert.ErrorIs(t, errs[0], tc.wantErr)
			case tc.anyErr:
				assert.Len(t, errs, 1)
			default:
				assert.Empty(t, errs)
			}
		})
	}
}

func TestPathWriter(t *testing.T) {
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	require.NoError(t, enc.WriteToken(jsontext.BeginObject))
	require.NoError(t, enc.WriteToken(jsontext.String("rooms")))
	require.NoError(t, enc.WriteToken(jsontext.BeginObject))
	pw := NewPathWriter(enc)
	require.NoError(t, pw.Write([]string{"!a", "sessions", "s1"}, 1))
	require.NoError(t, pw.Write([]string{"!a", "sessions", "s2"}, 2))
	require.NoError(t, pw.Write([]string{"!b", "sessions", "s1"}, jsontext.Value(`{"raw":true}`)))
	require.NoError(t, pw.Write([]string{"!c"}, map[string]any{}))
	require.NoError(t, pw.Close())
	require.NoError(t, enc.WriteToken(jsontext.EndObject))
	require.NoError(t, enc.WriteToken(jsontext.EndObject))
	assert.JSONEq(t, `{"rooms":{
		"!a":{"sessions":{"s1":1,"s2":2}},
		"!b":{"sessions":{"s1":{"raw":true}}},
		"!c":{}
	}}`, buf.String())
}

func TestPathWriterErrors(t *testing.T) {
	newWriter := func(t *testing.T) *PathWriter {
		enc := jsontext.NewEncoder(&bytes.Buffer{})
		require.NoError(t, enc.WriteToken(jsontext.BeginObject))
		return NewPathWriter(enc)
	}
	t.Run("empty path", func(t *testing.T) {
		assert.ErrorIs(t, newWriter(t).Write(nil, 1), ErrEmptyPath)
	})
	t.Run("reopened parent", func(t *testing.T) {
		pw := newWriter(t)
		require.NoError(t, pw.Write([]string{"a", "x"}, 1))
		require.NoError(t, pw.Write([]string{"b", "x"}, 1))
		assert.Error(t, pw.Write([]string{"a", "y"}, 1))
	})
	t.Run("repeated leaf", func(t *testing.T) {
		pw := newWriter(t)
		require.NoError(t, pw.Write([]string{"a", "b"}, 1))
		assert.Error(t, pw.Write([]string{"a", "b"}, 2))
	})
}
