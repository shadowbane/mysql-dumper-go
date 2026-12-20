// Package php reads and writes PHP's serialize() format without losing
// anything: arrays keep their key order and key types, and values Go has no
// type for (objects, enums, custom-serialized classes) are kept as the exact
// bytes PHP wrote.
package php

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Value is one of: nil, bool, int64, float64, string (any bytes), *Array, or
// Raw.
type Value any

// Raw is a serialized PHP value kept verbatim: an object (O:), a
// custom-serialized object (C:) or an enum case (E:).
type Raw string

// Key is a PHP array key: an int or a string.
type Key struct {
	Int   int64
	Str   string
	IsInt bool
}

// IntKey returns an integer array key.
func IntKey(i int64) Key { return Key{Int: i, IsInt: true} }

// StrKey returns a string array key. Like PHP, a string holding a canonical
// decimal integer ("5", "-3", but not "05") becomes an integer key.
func StrKey(s string) Key {
	if i, err := strconv.ParseInt(s, 10, 64); err == nil && strconv.FormatInt(i, 10) == s {
		return IntKey(i)
	}

	return Key{Str: s}
}

// String returns the key as PHP would print it.
func (k Key) String() string {
	if k.IsInt {
		return strconv.FormatInt(k.Int, 10)
	}

	return k.Str
}

// Array is an ordered PHP array.
type Array struct {
	Keys   []Key
	Values []Value
	// Raws holds each element's value exactly as it was serialized, when
	// the array came from [Decode]; it is nil for arrays built in Go.
	Raws []string

	index map[Key]int // built on demand for large arrays
}

// Len returns the number of elements.
func (a *Array) Len() int { return len(a.Keys) }

// Index returns the position of key, or -1.
func (a *Array) Index(key Key) int {
	if len(a.Keys) < 16 {
		return slices.Index(a.Keys, key)
	}
	if a.index == nil || len(a.index) != len(a.Keys) {
		a.index = make(map[Key]int, len(a.Keys))
		for i, k := range a.Keys {
			a.index[k] = i
		}
	}
	if i, ok := a.index[key]; ok {
		return i
	}

	return -1
}

// Get returns the value under the string key name.
func (a *Array) Get(name string) (Value, bool) {
	if i := a.Index(StrKey(name)); i >= 0 {
		return a.Values[i], true
	}

	return nil, false
}

// Set appends or replaces key.
func (a *Array) Set(key Key, v Value) {
	if i := a.Index(key); i >= 0 {
		a.Values[i] = v
		if a.Raws != nil {
			a.Raws[i] = ""
		}

		return
	}
	a.Keys = append(a.Keys, key)
	a.Values = append(a.Values, v)
	if a.Raws != nil {
		a.Raws = append(a.Raws, "")
	}
	if a.index != nil {
		a.index[key] = len(a.Keys) - 1
	}
}

// IsList reports whether the keys are exactly 0..n-1 in order.
func (a *Array) IsList() bool {
	for i, k := range a.Keys {
		if !k.IsInt || k.Int != int64(i) {
			return false
		}
	}

	return true
}

// ErrReference is returned for PHP references (r: and R:). Their indexes
// count every value in the whole payload, so they can't be kept safely when
// other parts of the payload change.
var ErrReference = errors.New("php: references (r:/R:) are not supported")

// Decode parses exactly one serialized value.
func Decode(data []byte) (v Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			v, err = nil, fmt.Errorf("php: malformed value: %v", r)
		}
	}()

	d := decoder{data: data}
	v, err = d.value()
	if err == nil && d.pos != len(d.data) {
		err = fmt.Errorf("php: %d trailing bytes", len(d.data)-d.pos)
	}

	return v, err
}

// maxDepth bounds nesting so hostile input can't exhaust the stack.
const maxDepth = 512

type decoder struct {
	data  []byte
	pos   int
	depth int
}

func (d *decoder) fail(format string, args ...any) error {
	return fmt.Errorf("php: at byte %d: %s", d.pos, fmt.Sprintf(format, args...))
}

func (d *decoder) expect(b byte) error {
	if d.pos >= len(d.data) || d.data[d.pos] != b {
		return d.fail("expected %q", b)
	}
	d.pos++

	return nil
}

// until reads up to (not including) the next stop byte and consumes it.
func (d *decoder) until(stop byte) (string, error) {
	i := bytes.IndexByte(d.data[d.pos:], stop)
	if i < 0 {
		return "", d.fail("missing %q", stop)
	}
	s := string(d.data[d.pos : d.pos+i])
	d.pos += i + 1

	return s, nil
}

func (d *decoder) int(stop byte) (int64, error) {
	s, err := d.until(stop)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, d.fail("bad integer %q", s)
	}

	return n, nil
}

func (d *decoder) length(stop byte) (int, error) {
	n, err := d.int(stop)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > int64(len(d.data)) {
		return 0, d.fail("bad length %d", n)
	}

	return int(n), nil
}

// quoted reads `"<n bytes>"`.
func (d *decoder) quoted(n int) (string, error) {
	if err := d.expect('"'); err != nil {
		return "", err
	}
	if d.pos+n > len(d.data) {
		return "", d.fail("string runs past the end")
	}
	s := string(d.data[d.pos : d.pos+n])
	d.pos += n
	if err := d.expect('"'); err != nil {
		return "", err
	}

	return s, nil
}

func (d *decoder) value() (Value, error) {
	if d.pos+1 >= len(d.data) {
		return nil, d.fail("unexpected end")
	}
	d.depth++
	defer func() { d.depth-- }()
	if d.depth > maxDepth {
		return nil, d.fail("nested too deeply")
	}

	start := d.pos
	tag := d.data[d.pos]
	if tag == 'N' {
		d.pos++

		return nil, d.expect(';')
	}
	d.pos++
	if err := d.expect(':'); err != nil {
		return nil, err
	}

	switch tag {
	case 'b':
		s, err := d.until(';')
		if err != nil || (s != "0" && s != "1") {
			return nil, d.fail("bad bool")
		}

		return s == "1", nil
	case 'i':
		return d.int(';')
	case 'd':
		s, err := d.until(';')
		if err != nil {
			return nil, err
		}

		return parseFloat(s)
	case 's':
		n, err := d.length(':')
		if err != nil {
			return nil, err
		}
		s, err := d.quoted(n)
		if err != nil {
			return nil, err
		}

		return s, d.expect(';')
	case 'a':
		n, err := d.length(':')
		if err != nil {
			return nil, err
		}

		return d.array(n)
	case 'O':
		n, err := d.length(':')
		if err != nil {
			return nil, err
		}
		if _, err := d.quoted(n); err != nil {
			return nil, err
		}
		if err := d.expect(':'); err != nil {
			return nil, err
		}
		props, err := d.length(':')
		if err != nil {
			return nil, err
		}
		if _, err := d.array(props); err != nil {
			return nil, err
		}

		return Raw(d.data[start:d.pos]), nil
	case 'C':
		n, err := d.length(':')
		if err != nil {
			return nil, err
		}
		if _, err := d.quoted(n); err != nil {
			return nil, err
		}
		if err := d.expect(':'); err != nil {
			return nil, err
		}
		size, err := d.length(':')
		if err != nil {
			return nil, err
		}
		if err := d.expect('{'); err != nil {
			return nil, err
		}
		if d.pos+size > len(d.data) {
			return nil, d.fail("object runs past the end")
		}
		d.pos += size
		if err := d.expect('}'); err != nil {
			return nil, err
		}

		return Raw(d.data[start:d.pos]), nil
	case 'E':
		n, err := d.length(':')
		if err != nil {
			return nil, err
		}
		if _, err := d.quoted(n); err != nil {
			return nil, err
		}
		if err := d.expect(';'); err != nil {
			return nil, err
		}

		return Raw(d.data[start:d.pos]), nil
	case 'r', 'R':
		return nil, ErrReference
	}

	return nil, d.fail("unknown type %q", tag)
}

// array reads `{key value ...}` with n elements; the `a:n:` prefix is
// already consumed.
func (d *decoder) array(n int) (*Array, error) {
	if err := d.expect('{'); err != nil {
		return nil, err
	}
	a := &Array{
		Keys:   make([]Key, 0, min(n, 1024)),
		Values: make([]Value, 0, min(n, 1024)),
		Raws:   make([]string, 0, min(n, 1024)),
	}
	seen := make(map[Key]bool, min(n, 1024))
	for range n {
		k, err := d.value()
		if err != nil {
			return nil, err
		}
		var key Key
		switch k := k.(type) {
		case int64:
			key = IntKey(k)
		case string:
			key = StrKey(k) // PHP turns "5" into 5 inside arrays
		default:
			return nil, d.fail("array key must be int or string")
		}
		if seen[key] {
			return nil, d.fail("duplicate array key %q", key.String())
		}
		seen[key] = true
		start := d.pos
		v, err := d.value()
		if err != nil {
			return nil, err
		}
		a.Keys = append(a.Keys, key)
		a.Values = append(a.Values, v)
		a.Raws = append(a.Raws, string(d.data[start:d.pos]))
	}

	return a, d.expect('}')
}

func parseFloat(s string) (float64, error) {
	switch s {
	case "INF":
		return math.Inf(1), nil
	case "-INF":
		return math.Inf(-1), nil
	case "NAN":
		return math.NaN(), nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("php: bad float %q", s)
	}

	return f, nil
}

// Encode serializes v the way PHP's serialize() does.
func Encode(v Value) ([]byte, error) {
	var b bytes.Buffer
	if err := encode(&b, v); err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}

// EncodeString serializes a PHP string.
func EncodeString(s string) []byte {
	b, _ := Encode(s)

	return b
}

func encode(b *bytes.Buffer, v Value) error {
	switch v := v.(type) {
	case nil:
		b.WriteString("N;")
	case bool:
		if v {
			b.WriteString("b:1;")
		} else {
			b.WriteString("b:0;")
		}
	case int64:
		fmt.Fprintf(b, "i:%d;", v)
	case int:
		fmt.Fprintf(b, "i:%d;", v)
	case float64:
		b.WriteString("d:")
		b.WriteString(formatFloat(v))
		b.WriteByte(';')
	case string:
		fmt.Fprintf(b, "s:%d:\"%s\";", len(v), v)
	case Raw:
		b.WriteString(string(v))
	case *Array:
		fmt.Fprintf(b, "a:%d:{", v.Len())
		for i, k := range v.Keys {
			if k.IsInt {
				fmt.Fprintf(b, "i:%d;", k.Int)
			} else {
				fmt.Fprintf(b, "s:%d:\"%s\";", len(k.Str), k.Str)
			}
			if v.Raws != nil && v.Raws[i] != "" {
				b.WriteString(v.Raws[i])

				continue
			}
			if err := encode(b, v.Values[i]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("php: can't serialize %T", v)
	}

	return nil
}

// formatFloat matches PHP's serialize_precision=-1 output closely enough for
// unserialize() to read back the same float.
func formatFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "INF"
	case math.IsInf(f, -1):
		return "-INF"
	case math.IsNaN(f):
		return "NAN"
	}
	s := strconv.FormatFloat(f, 'G', -1, 64)
	if i := bytes.IndexByte([]byte(s), 'E'); i >= 0 && !bytes.Contains([]byte(s[:i]), []byte(".")) {
		s = s[:i] + ".0" + s[i:] // PHP prints 1.0E+25, not 1E+25
	}

	return s
}

// DecodeObject splits a serialized object (O:) into its class name and its
// properties. Protected properties are keyed "\x00*\x00name", private ones
// "\x00Class\x00name", as PHP writes them.
func DecodeObject(raw Raw) (class string, props *Array, err error) {
	defer func() {
		if r := recover(); r != nil {
			class, props, err = "", nil, fmt.Errorf("php: malformed object: %v", r)
		}
	}()

	d := decoder{data: []byte(raw)}
	if len(raw) < 2 || raw[0] != 'O' || raw[1] != ':' {
		return "", nil, errors.New("php: not an object")
	}
	d.pos = 2
	n, err := d.length(':')
	if err != nil {
		return "", nil, err
	}
	if class, err = d.quoted(n); err != nil {
		return "", nil, err
	}
	if err := d.expect(':'); err != nil {
		return "", nil, err
	}
	count, err := d.length(':')
	if err != nil {
		return "", nil, err
	}
	if props, err = d.array(count); err != nil {
		return "", nil, err
	}
	if d.pos != len(d.data) {
		return "", nil, errors.New("php: trailing bytes after object")
	}

	return class, props, nil
}
