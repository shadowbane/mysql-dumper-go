package phpsession

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

const (
	testAppKey = "base64:cGhwc2Vzc2lvbi10ZXN0LWtleS0zMi1ieXRlcyE="
	testHash   = "$2y$12$abcdefghijklmnopqrstuuJ3Q8Qz1vYpVQe0o4sQ5n6m7k8l9a0bC"
	testUserID = "01JDXZ6V8Q2W3E4R5T6Y7U8I9O"
)

var goKey = []byte("phpsession-test-key-32-bytes!!!!")

func testTranslator(users map[string]string) translator {
	return translator{
		guard:  "web",
		appKey: testAppKey,
		goKeys: [][]byte{goKey},
		find: func(id string) (user, error) {
			pw, ok := users[id]

			return user{found: ok, password: pw}, nil
		},
	}
}

// ps serializes a PHP string.
func ps(v string) string { return `s:` + strconv.Itoa(len(v)) + `:"` + v + `";` }

// phpSession builds a serialized PHP session the way Laravel writes one.
func phpSession(t *testing.T, extra string, n int) *php.Array {
	t.Helper()
	s := `a:` + strconv.Itoa(4+n) + `:{` + ps("_token") + ps("tok0123456789012345678901234567890123456") +
		ps("_previous") + `a:2:{` + ps("url") + ps("https://myapp.test/abc") + ps("route") + ps("home") + `}` +
		ps("_flash") + `a:2:{` + ps("old") + `a:0:{}` + ps("new") + `a:1:{i:0;` + ps("status") + `}}` +
		ps("status") + ps("Saved") + extra + `}`
	v, err := php.Decode([]byte(s))
	if err != nil {
		t.Fatalf("fixture: %v\n%s", err, s)
	}

	return v.(*php.Array)
}

func loginAttrs(id string) string {
	return ps(loginKey("web")) + ps(id) + ps("password_hash_web") + ps(hmacHex([]byte(testAppKey), testHash))
}

func roundTrip(t *testing.T, tr translator, p payload, current *php.Array) payload {
	t.Helper()
	b, _ := json.Marshal(p)
	back, err := decodePayload(b)
	if err != nil {
		t.Fatal(err)
	}

	return back
}

func TestFromPHPMapsSpecialKeys(t *testing.T) {
	p, err := testTranslator(nil).fromPHP(phpSession(t, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if p.Token != "tok0123456789012345678901234567890123456" || p.PreviousURL != "https://myapp.test/abc" {
		t.Errorf("token/previous = %q %q", p.Token, p.PreviousURL)
	}
	if len(p.FlashNew) != 1 || p.FlashNew[0] != "status" || len(p.FlashOld) != 0 {
		t.Errorf("flash = %v %v", p.FlashNew, p.FlashOld)
	}
	if p.Data["status"] != "Saved" || len(p.Data) != 2 || p.Data[stashKey] == nil {
		t.Errorf("data = %#v", p.Data)
	}
}

func TestFromPHPVerifiedLoginBecomesGoLogin(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash})
	p, err := tr.fromPHP(phpSession(t, loginAttrs(testUserID), 2))
	if err != nil {
		t.Fatal(err)
	}
	if goUserID(p.Data) != testUserID {
		t.Fatalf("Go user = %q, data %#v", goUserID(p.Data), p.Data)
	}
	fp := p.Data[goAuth].(map[string]any)["web"].(map[string]any)["fingerprint"]
	if fp != hmacHex(goKey, testHash) {
		t.Errorf("fingerprint = %v", fp)
	}
	if _, ok := p.Data[loginKey("web")]; ok {
		t.Error("PHP login key leaked into Go data")
	}
}

func TestFromPHPUnverifiableLoginStaysGuestAndPassesThrough(t *testing.T) {
	cases := map[string]map[string]string{
		"unknown user":     {},
		"password changed": {testUserID: "$2y$12$someOtherHashxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},
	}
	for name, users := range cases {
		tr := testTranslator(users)
		current := phpSession(t, loginAttrs(testUserID), 2)
		p, err := tr.fromPHP(current)
		if err != nil {
			t.Fatal(err)
		}
		if goUserID(p.Data) != "" {
			t.Errorf("%s: Go signed in %q", name, goUserID(p.Data))
		}
		// A Go request that changes nothing must keep the PHP login intact.
		attrs, err := tr.toPHP(roundTrip(t, tr, p, current), current)
		if err != nil {
			t.Fatal(err)
		}
		if id, _ := attrs.Get(loginKey("web")); id != testUserID {
			t.Errorf("%s: PHP login lost: %#v", name, id)
		}
	}
}

func TestUnchangedSessionIsWrittenBackByteForByte(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash})
	extra := loginAttrs(testUserID) +
		ps("obj") + `O:8:"stdClass":1:{s:1:"a";i:1;}` +
		ps("order") + `a:3:{s:2:"10";i:1;i:5;i:2;s:1:"a";i:3;}` +
		ps("float") + `d:2.5;` + ps("big") + `i:9007199254740993;`
	current := phpSession(t, extra, 6)
	before, _ := php.Encode(current)

	p, err := tr.fromPHP(current)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := tr.toPHP(roundTrip(t, tr, p, current), current)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := php.Encode(attrs)
	if string(after) != string(before) {
		t.Errorf("changed\nbefore: %s\nafter:  %s", before, after)
	}
}

func TestGoLoginWritesPHPLoginKeys(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash, "42": testHash})
	for _, id := range []string{testUserID, "42"} {
		p := payload{Token: "t", Data: map[string]any{goAuth: map[string]any{"web": map[string]any{"id": id, "fingerprint": "x"}}}}
		attrs, err := tr.toPHP(roundTrip(t, tr, p, nil), nil)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := attrs.Get(loginKey("web"))
		want := php.Value(id)
		if id == "42" {
			want = int64(42)
		}
		if got != want {
			t.Errorf("login = %#v, want %#v", got, want)
		}
		if h, _ := attrs.Get(passwordKey("web")); h != hmacHex([]byte(testAppKey), testHash) {
			t.Errorf("password hash = %#v", h)
		}
		if _, ok := attrs.Get(goAuth); ok {
			t.Error("_auth leaked into PHP session")
		}
	}
}

func TestGoLogoutRemovesPHPLogin(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash})
	current := phpSession(t, loginAttrs(testUserID), 2)
	p, _ := tr.fromPHP(current)
	delete(p.Data, goAuth)
	attrs, err := tr.toPHP(roundTrip(t, tr, p, current), current)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{loginKey("web"), passwordKey("web")} {
		if _, ok := attrs.Get(k); ok {
			t.Errorf("%s still set after Go logout", k)
		}
	}
}

func TestGoLoginReplacesStalePHPLogin(t *testing.T) {
	tr := testTranslator(map[string]string{"7": testHash}) // PHP's user is unknown to Go
	current := phpSession(t, loginAttrs(testUserID), 2)
	p, _ := tr.fromPHP(current)
	p.Data[goAuth] = map[string]any{"web": map[string]any{"id": "7"}}
	attrs, err := tr.toPHP(roundTrip(t, tr, p, current), current)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := attrs.Get(loginKey("web")); id != int64(7) {
		t.Errorf("login = %#v", id)
	}
	n := 0
	for _, k := range attrs.Keys {
		if strings.HasPrefix(k.String(), "login_web_") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d login keys", n)
	}
}

func TestForgedMarkerIsNotUnserializedByPHP(t *testing.T) {
	tr := testTranslator(nil)
	raw := `O:8:"Exploit":0:{}`
	forged := map[string]any{php.RawKey: base64.StdEncoding.EncodeToString([]byte(raw)), php.SigKey: "0000"}
	p := payload{Token: "t", Data: map[string]any{"_old_input": map[string]any{"name": forged}}}
	attrs, err := tr.toPHP(roundTrip(t, tr, p, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := php.Encode(attrs)
	if strings.Contains(string(out), `;O:8:"Exploit"`) {
		t.Errorf("forged object reached PHP: %s", out)
	}
}

func TestRegeneratedSessionKeepsPHPValuesByteForByte(t *testing.T) {
	// Laravel Go's login regenerates the id: Write finds no current value.
	tr := testTranslator(map[string]string{testUserID: testHash})
	extra := loginAttrs(testUserID) +
		ps("obj") + `O:8:"stdClass":1:{s:1:"a";i:1;}` +
		ps("order") + `a:3:{i:10;i:1;i:5;i:2;s:1:"a";i:3;}` +
		ps("float") + `d:2;` + ps("bin") + "s:2:\"\xff\xfe\";"
	current := phpSession(t, extra, 6)
	before, _ := php.Encode(current)
	p, _ := tr.fromPHP(current)
	attrs, err := tr.toPHP(roundTrip(t, tr, p, current), nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := php.Encode(attrs)
	if string(after) != string(before) {
		t.Errorf("changed\nbefore: %q\nafter:  %q", before, after)
	}
}

func TestPHPChangesDuringAGoRequestAreKept(t *testing.T) {
	tr := testTranslator(nil)
	read := phpSession(t, "", 0)
	p, _ := tr.fromPHP(read)
	p.Data["go_key"] = "from go"

	// Meanwhile PHP changed status and added a key.
	now := phpSession(t, ps("php_new")+ps("added"), 1)
	now.Set(php.StrKey("status"), "Changed by PHP")

	attrs, err := tr.toPHP(roundTrip(t, tr, p, now), now)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]php.Value{"status": "Changed by PHP", "php_new": "added", "go_key": "from go"} {
		if got, _ := attrs.Get(k); got != want {
			t.Errorf("%s = %#v, want %#v", k, got, want)
		}
	}
}

func TestGoDeleteAndFlushReachPHP(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash})
	current := phpSession(t, loginAttrs(testUserID), 2)
	p, _ := tr.fromPHP(current)
	delete(p.Data, "status")
	attrs, _ := tr.toPHP(roundTrip(t, tr, p, current), current)
	if _, ok := attrs.Get("status"); ok {
		t.Error("Go delete not applied")
	}

	// Flush drops Go's data, snapshot included: Go's view is the whole session.
	attrs, _ = tr.toPHP(roundTrip(t, tr, payload{Token: "t", Data: map[string]any{}}, current), current)
	if _, ok := attrs.Get(loginKey("web")); ok {
		t.Error("PHP login survived a Go flush")
	}
}

func TestPHPAttributeNamedAuthIsHiddenFromGo(t *testing.T) {
	tr := testTranslator(map[string]string{testUserID: testHash})
	evil := ps("_auth") + `a:1:{` + ps("web") + `a:2:{` + ps("id") + ps(testUserID) + ps("fingerprint") + ps("bad") + `}}`
	current := phpSession(t, evil, 1)
	p, _ := tr.fromPHP(current)
	if goUserID(p.Data) != "" {
		t.Fatalf("Go trusted a PHP _auth attribute: %#v", p.Data[goAuth])
	}
	attrs, _ := tr.toPHP(roundTrip(t, tr, p, current), current)
	if _, ok := attrs.Get("_auth"); !ok {
		t.Error("PHP's own _auth attribute was dropped")
	}
}

func TestPreviousRouteKeptOnlyWhileURLUnchanged(t *testing.T) {
	tr := testTranslator(nil)
	current := phpSession(t, "", 0)
	p, _ := tr.fromPHP(current)

	attrs, _ := tr.toPHP(roundTrip(t, tr, p, current), current)
	prev, _ := attrs.Get(phpPrevious)
	if route, _ := prev.(*php.Array).Get("route"); route != "home" {
		t.Errorf("route dropped: %#v", prev)
	}

	p.PreviousURL = "https://myapp.test/other"
	attrs, _ = tr.toPHP(roundTrip(t, tr, p, current), current)
	prev, _ = attrs.Get(phpPrevious)
	if _, ok := prev.(*php.Array).Get("route"); ok {
		t.Error("stale route kept after the URL changed")
	}
}

func TestFlashAgesAcrossFormats(t *testing.T) {
	tr := testTranslator(nil)
	current := phpSession(t, "", 0)
	p, _ := tr.fromPHP(current)
	// Laravel Go ages flash data at the end of the request.
	p.FlashOld, p.FlashNew = p.FlashNew, nil
	attrs, _ := tr.toPHP(roundTrip(t, tr, p, current), current)
	flash, _ := attrs.Get(phpFlash)
	old, _ := flash.(*php.Array).Get("old")
	nw, _ := flash.(*php.Array).Get("new")
	if got := stringList(old); len(got) != 1 || got[0] != "status" || stringList(nw) == nil || len(stringList(nw)) != 0 {
		t.Errorf("flash = %#v", flash)
	}
}
