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

func TestMembersRejectsOverread(t *testing.T) {
	dec := jsontext.NewDecoder(strings.NewReader(`{"a": 1, "b": 2}`))
	var lastErr error
	for _, err := range Members(dec) {
		if err != nil {
			lastErr = err
			break
		}
		_, _ = dec.ReadValue()
		_, _ = dec.ReadToken()
	}
	assert.ErrorIs(t, lastErr, ErrValueOverread)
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

func TestPathWriterRejectsReopenedParent(t *testing.T) {
	enc := jsontext.NewEncoder(&bytes.Buffer{})
	require.NoError(t, enc.WriteToken(jsontext.BeginObject))
	pw := NewPathWriter(enc)
	require.NoError(t, pw.Write([]string{"a", "x"}, 1))
	require.NoError(t, pw.Write([]string{"b", "x"}, 1))
	assert.Error(t, pw.Write([]string{"a", "y"}, 1))
}
