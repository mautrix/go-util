// Copyright (C) 2026 Nick Mills-Barrett
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package shape

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Pblite describes a pblite message (a protobuf message encoded as a JSON
// array, where element i holds field i+1) without a schema, e.g.
// "{1:s16,3:n=7,4{1:s4,2:b},8{1{1:n},2{1:n}}}". Each non-null field is its
// number and kind: n for numbers, with the value when it's an integer from 0 to
// 255, s plus the length for strings, b for booleans, or its own shape in braces
// for nested arrays, which can be messages or repeated fields. A trailing object
// holds fields by number, as in pblite's extension form, and fields with keys
// that aren't numbers are counted as "N other". At most 32 fields are
// described per message and 8 messages deep, and output over 2048 bytes is cut
// off. Data that isn't a JSON array is described as "invalid".
func Pblite(data []byte) string {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return ""
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var message []any
	if dec.Decode(&message) != nil || message == nil {
		return "invalid"
	} else if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "invalid"
	}
	return PbliteValue(message)
}

// PbliteValue is like Pblite, but takes a message that has already been
// decoded with encoding/json.
func PbliteValue(message []any) string {
	var sb strings.Builder
	writePbliteMessage(&sb, message, 0)
	if sb.Len() > maxProtoLen {
		return sb.String()[:maxProtoLen] + "..."
	}
	return sb.String()
}

type pbliteField struct {
	num   int
	value any
}

func pbliteFields(message []any) (fields []pbliteField, other int) {
	if len(message) > 0 {
		if extra, ok := message[len(message)-1].(map[string]any); ok {
			message = message[:len(message)-1]
			for key, value := range extra {
				num, err := strconv.Atoi(key)
				if err != nil || num < 1 || num > maxProtoFieldNum {
					other++
				} else if value != nil {
					fields = append(fields, pbliteField{num, value})
				}
			}
		}
	}
	for i, value := range message {
		if value != nil {
			fields = append(fields, pbliteField{i + 1, value})
		}
	}
	slices.SortStableFunc(fields, func(a, b pbliteField) int { return a.num - b.num })
	return
}

func writePbliteMessage(sb *strings.Builder, message []any, depth int) {
	sb.WriteByte('{')
	defer sb.WriteByte('}')
	if depth >= maxProtoDepth {
		sb.WriteString("...")
		return
	}
	fields, other := pbliteFields(message)
	for i, field := range fields {
		if i >= maxProtoFields || sb.Len() > maxProtoLen {
			sb.WriteString(",...")
			return
		} else if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(field.num))
		switch value := field.value.(type) {
		case []any:
			writePbliteMessage(sb, value, depth+1)
		case string:
			sb.WriteString(":s")
			sb.WriteString(strconv.Itoa(len(value)))
		case bool:
			sb.WriteString(":b")
		case json.Number:
			sb.WriteString(":n")
			if num, err := strconv.ParseUint(value.String(), 10, 8); err == nil && num <= maxProtoVarint {
				sb.WriteByte('=')
				sb.WriteString(strconv.FormatUint(num, 10))
			}
		case float64:
			sb.WriteString(":n")
			if value >= 0 && value <= maxProtoVarint && value == float64(int(value)) {
				sb.WriteByte('=')
				sb.WriteString(strconv.Itoa(int(value)))
			}
		default:
			sb.WriteString(":invalid")
		}
	}
	if other > 0 {
		if len(fields) > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(other))
		sb.WriteString(" other")
	}
}
