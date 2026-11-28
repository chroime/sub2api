package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"unicode/utf8"
)

// JSON matching preserves numbers without float conversion and rejects
// ambiguous inputs (duplicate keys, invalid Unicode, trailing JSON, deep trees).
// These requests retain exact-byte matching instead of losing information.
func canonicalGrokReplayJSON(body []byte) []byte {
	if !utf8.Valid(body) || !json.Valid(body) || !validGrokReplayJSONSurrogates(body) {
		return body
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	value, err := decodeGrokReplayJSON(decoder, 0)
	if err != nil {
		return body
	}
	if _, err = decoder.Token(); err != io.EOF {
		return body
	}
	normalized, err := json.Marshal(value)
	if err != nil {
		return body
	}
	return normalized
}

func decodeGrokReplayJSON(decoder *json.Decoder, depth int) (any, error) {
	if depth > 128 {
		return nil, fmt.Errorf("JSON depth limit")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch token {
	case json.Delim('{'):
		object := map[string]any{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("invalid object key")
			}
			if _, exists := object[key]; exists {
				return nil, fmt.Errorf("duplicate object key")
			}
			value, err := decodeGrokReplayJSON(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, fmt.Errorf("invalid object")
		}
		return object, nil
	case json.Delim('['):
		array := []any{}
		for decoder.More() {
			value, err := decodeGrokReplayJSON(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, fmt.Errorf("invalid array")
		}
		return array, nil
	case json.Delim('}'), json.Delim(']'):
		return nil, fmt.Errorf("unexpected delimiter")
	default:
		return token, nil
	}
}

// encoding/json accepts unpaired UTF-16 escapes by replacing them with U+FFFD.
// Check the original escapes so valid U+FFFD strings still normalize normally.
// Called only for syntactically valid JSON, where backslashes occur in strings.
func validGrokReplayJSONSurrogates(body []byte) bool {
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			continue
		}
		i++
		if body[i] != 'u' {
			continue
		}
		value, _ := strconv.ParseUint(string(body[i+1:i+5]), 16, 16)
		i += 4
		if value >= 0xdc00 && value <= 0xdfff {
			return false
		}
		if value < 0xd800 || value > 0xdbff {
			continue
		}
		if i+6 >= len(body) || body[i+1] != '\\' || body[i+2] != 'u' {
			return false
		}
		low, err := strconv.ParseUint(string(body[i+3:i+7]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}
