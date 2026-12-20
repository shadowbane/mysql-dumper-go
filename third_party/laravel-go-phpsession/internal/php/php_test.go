package php

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestRoundTripIsByteIdentical(t *testing.T) {
	cases := []string{
		`N;`, `b:1;`, `b:0;`, `i:-42;`, `d:0.1;`, `d:1.0E+25;`, `d:INF;`, `s:0:"";`, `s:5:"héé";`,
		`s:3:"a"b";`, // quotes inside are length-delimited
		`a:0:{}`,
		`a:2:{i:0;s:1:"x";i:1;s:1:"y";}`,
		`a:3:{i:10;i:1;i:5;i:2;s:1:"a";a:1:{i:0;N;}}`, // key order and types kept
		`O:8:"stdClass":1:{s:1:"a";O:8:"stdClass":0:{}}`,
		`a:2:{s:6:"errors";O:31:"Illuminate\Support\ViewErrorBag":1:{s:7:"` + "\x00*\x00" + `bags";a:0:{}}s:1:"n";i:1;}`,
		`a:1:{s:4:"enum";E:11:"Status:Open";}`,
		`C:11:"ArrayObject":21:{x:i:0;a:0:{};m:a:0:{}}`,
	}
	for _, in := range cases {
		v, err := Decode([]byte(in))
		if err != nil {
			t.Fatalf("Decode(%q): %v", in, err)
		}
		out, err := Encode(v)
		if err != nil {
			t.Fatalf("Encode(%q): %v", in, err)
		}
		// Floats are re-formatted, everything else is exact.
		if _, isFloat := v.(float64); !isFloat && string(out) != in {
			t.Errorf("round trip changed\n in: %q\nout: %q", in, out)
		}
	}
}

func TestDecodeValues(t *testing.T) {
	v, err := Decode([]byte(`a:3:{s:1:"a";i:1;i:7;d:1.5;s:1:"o";O:8:"stdClass":0:{}}`))
	if err != nil {
		t.Fatal(err)
	}
	a := v.(*Array)
	want := []Key{StrKey("a"), IntKey(7), StrKey("o")}
	if !reflect.DeepEqual(a.Keys, want) {
		t.Fatalf("keys = %#v", a.Keys)
	}
	if a.Values[0] != int64(1) || a.Values[1] != 1.5 || a.Values[2] != Raw(`O:8:"stdClass":0:{}`) {
		t.Errorf("values = %#v", a.Values)
	}
	if f, _ := Decode([]byte(`d:NAN;`)); !math.IsNaN(f.(float64)) {
		t.Error("NAN")
	}
}

func TestMalformedInputErrorsWithoutPanic(t *testing.T) {
	for _, in := range []string{
		``, `s:99:"x";`, `a:1:{`, `i:`, `s:`, `a:-1:{}`, `O:3:"Foo":1:{}`, `b:2;`, `x:1;`,
		`i:1;junk`, `C:3:"Foo":99:{}`, `s:1:"ab";`, `a:1:{d:1.5;i:1;}`,
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("Decode(%q): expected error", in)
		}
	}
}

func TestNumericStringKeysBecomeIntsAndDuplicatesFail(t *testing.T) {
	v, err := Decode([]byte(`a:1:{s:1:"5";s:1:"x";}`))
	if err != nil || v.(*Array).Keys[0] != IntKey(5) {
		t.Fatalf("got %#v, %v", v, err)
	}
	if _, err := Decode([]byte(`a:2:{i:5;i:1;s:1:"5";i:2;}`)); err == nil {
		t.Fatal("duplicate key accepted")
	}
}

func TestLargeArrayLookupUsesIndex(t *testing.T) {
	a := &Array{}
	for i := range 5000 {
		a.Set(IntKey(int64(i)), int64(i))
	}
	if a.Index(IntKey(4999)) != 4999 || a.Index(IntKey(5000)) != -1 {
		t.Fatal("index lookup wrong")
	}
	a.Set(StrKey("x"), "y")
	if a.Index(StrKey("x")) != 5000 {
		t.Fatal("index not updated on append")
	}
}

func TestReferencesAreRejected(t *testing.T) {
	_, err := Decode([]byte(`a:2:{i:0;s:1:"x";i:1;R:2;}`))
	if !errors.Is(err, ErrReference) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeepNestingIsBounded(t *testing.T) {
	in := ""
	for range maxDepth + 10 {
		in += `a:1:{i:0;`
	}
	in += `N;`
	for range maxDepth + 10 {
		in += `}`
	}
	if _, err := Decode([]byte(in)); err == nil {
		t.Fatal("expected depth error")
	}
}

func TestStrKeyMatchesPHPCasting(t *testing.T) {
	for s, want := range map[string]Key{"5": IntKey(5), "-3": IntKey(-3), "05": {Str: "05"}, "5.0": {Str: "5.0"}, "a": {Str: "a"}} {
		if got := StrKey(s); got != want {
			t.Errorf("StrKey(%q) = %#v", s, got)
		}
	}
}

type testSigner struct{}

func (testSigner) Sign(raw string) string      { return "sig:" + hex.EncodeToString([]byte(raw)) }
func (testSigner) Verify(raw, sig string) bool { return sig == testSigner{}.Sign(raw) }

func TestToJSONAndBack(t *testing.T) {
	in := `a:5:{s:4:"list";a:2:{i:0;s:1:"x";i:1;i:2;}s:3:"map";a:1:{s:1:"k";b:1;}s:3:"obj";O:8:"stdClass":0:{}s:3:"big";i:9007199254740993;s:3:"bin";s:2:"` + "\xff\xfe" + `";}`
	v, _ := Decode([]byte(in))
	j := ToJSON(v, testSigner{}).(map[string]any)
	if !reflect.DeepEqual(j["list"], []any{"x", int64(2)}) {
		t.Errorf("list = %#v", j["list"])
	}
	for _, k := range []string{"obj", "big", "bin"} {
		if _, ok := j[k].(map[string]any)[RawKey]; !ok {
			t.Errorf("%s should be a marker: %#v", k, j[k])
		}
	}

	// Through real JSON (invalid UTF-8 must survive) and back.
	b, _ := json.Marshal(j)
	var decoded any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	_ = dec.Decode(&decoded)
	out, _ := Encode(FromJSON(decoded, testSigner{}))
	back, _ := Decode(out)
	for _, k := range []string{"obj", "big", "bin"} {
		want, _ := v.(*Array).Get(k)
		got, _ := back.(*Array).Get(k)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %#v, want %#v", k, got, want)
		}
	}
}

func TestForgedMarkerStaysData(t *testing.T) {
	raw := `O:8:"Exploit":0:{}`
	forged := map[string]any{RawKey: base64.StdEncoding.EncodeToString([]byte(raw)), SigKey: "forged"}
	got := FromJSON(forged, testSigner{})
	a, ok := got.(*Array)
	if !ok || a.Len() != 2 {
		t.Fatalf("forged marker became %#v", got)
	}
	out, _ := Encode(got)
	if bytes.Contains(out, []byte(`;O:8:"Exploit"`)) || bytes.HasPrefix(out, []byte(`O:`)) {
		t.Errorf("object reached PHP: %s", out)
	}
}

func TestCanonicalIgnoresNumberFormAndKeyOrder(t *testing.T) {
	a := map[string]any{"b": 1.0, "a": []any{int64(2)}}
	b := map[string]any{"a": []any{2.0}, "b": int64(1)}
	if Canonical(a) != Canonical(b) {
		t.Errorf("%s != %s", Canonical(a), Canonical(b))
	}
}
