package php

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
)

// A Signer authenticates raw markers, so that only values PHP itself stored
// can come back as PHP values. Request data can't forge a signature.
type Signer interface {
	Sign(raw string) string
	Verify(raw, sig string) bool
}

// Marker keys: a value Go has no type for appears in JSON as
// {"__php": base64(serialized bytes), "__sig": signature}.
const (
	RawKey = "__php"
	SigKey = "__sig"
)

// maxExactInt is the largest integer a JSON number survives in Go (float64).
const maxExactInt = 1 << 53

// ToJSON converts v into the JSON value Laravel Go keeps in its session:
// lists become arrays, other arrays objects. Values JSON can't hold exactly
// (objects, enums, invalid UTF-8, huge ints, INF/NAN) become signed markers
// holding their serialized bytes.
func ToJSON(v Value, s Signer) any {
	switch v := v.(type) {
	case nil, bool:
		return v
	case int64:
		if v > maxExactInt || v < -maxExactInt {
			return marker(v, s)
		}

		return v
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return marker(v, s)
		}

		return v
	case string:
		if !utf8.ValidString(v) {
			return marker(v, s)
		}

		return v
	case Raw:
		return marker(v, s)
	case *Array:
		if v.IsList() {
			out := make([]any, v.Len())
			for i, e := range v.Values {
				out[i] = ToJSON(e, s)
			}

			return out
		}
		out := make(map[string]any, v.Len())
		for i, k := range v.Keys {
			out[k.String()] = ToJSON(v.Values[i], s)
		}

		return out
	}

	return nil
}

func marker(v Value, s Signer) map[string]any {
	b, _ := Encode(v)
	raw := string(b)

	return map[string]any{RawKey: base64.StdEncoding.EncodeToString(b), SigKey: s.Sign(raw)}
}

// FromJSON converts a JSON value decoded with UseNumber back into a PHP
// value. A marker becomes the PHP value it holds only if its signature
// verifies; otherwise it stays an ordinary array, so request data can never
// inject a PHP object.
func FromJSON(v any, s Signer) Value {
	switch v := v.(type) {
	case nil, bool, string:
		return v
	case json.Number:
		if i, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return i
		}
		f, _ := v.Float64()
		if f == math.Trunc(f) && math.Abs(f) <= maxExactInt {
			return int64(f)
		}

		return f
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= maxExactInt {
			return int64(v)
		}

		return v
	case int64:
		return v
	case int:
		return int64(v)
	case []any:
		a := &Array{}
		for i, e := range v {
			a.Set(IntKey(int64(i)), FromJSON(e, s))
		}

		return a
	case map[string]any:
		if decoded, ok := Unmarker(v, s); ok {
			return decoded
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		a := &Array{}
		for _, k := range keys {
			a.Set(StrKey(k), FromJSON(v[k], s))
		}

		return a
	}

	return nil
}

// Unmarker returns the PHP value a correctly signed marker holds.
func Unmarker(m map[string]any, s Signer) (Value, bool) {
	enc, ok1 := m[RawKey].(string)
	sig, ok2 := m[SigKey].(string)
	if !ok1 || !ok2 || len(m) != 2 {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || !s.Verify(string(b), sig) {
		return nil, false
	}
	v, err := Decode(b)
	if err != nil {
		return nil, false
	}

	return v, true
}

// Canonical returns a comparable JSON encoding of a JSON value (object keys
// sorted, numbers normalized), used to tell whether Go changed a value.
func Canonical(v any) string {
	b, err := json.Marshal(normalize(v))
	if err != nil {
		return "\x00invalid"
	}

	return string(b)
}

func normalize(v any) any {
	switch v := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return i
		}
		f, _ := v.Float64()

		return normalize(f)
	case float64:
		if v == math.Trunc(v) && math.Abs(v) <= maxExactInt {
			return int64(v)
		}

		return v
	case int:
		return int64(v)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = normalize(e)
		}

		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = normalize(e)
		}

		return out
	}

	return v
}
