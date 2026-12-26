// Package strictjson checks private settings before decoding them into structs.
package strictjson

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode"
)

// UniqueFields rejects duplicate keys, including case variants matched by
// encoding/json. In the named map (if any), keys are case-sensitive IDs.
// Check before decoding because repeated arrays can reuse fields from earlier
// elements, including credentials and permissions.
func UniqueFields(data []byte, caseSensitiveMap string) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if !value(d, caseSensitiveMap, false) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func value(d *json.Decoder, caseSensitiveMap string, exact bool) bool {
	token, err := d.Token()
	if err != nil {
		return false
	}
	switch token {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok {
				return false
			}
			if !exact {
				name = strings.Map(fold, name)
			}
			if seen[name] {
				return false
			}
			seen[name] = true
			childMap := caseSensitiveMap != "" && strings.EqualFold(name, caseSensitiveMap)
			if !value(d, caseSensitiveMap, childMap) {
				return false
			}
		}
	case json.Delim('['):
		for d.More() {
			if !value(d, caseSensitiveMap, false) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token() // Decoder validates the matching closing delimiter.
	return err == nil
}

// Use the smallest rune in each EqualFold class, including non-ASCII variants.
func fold(r rune) rune {
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}
