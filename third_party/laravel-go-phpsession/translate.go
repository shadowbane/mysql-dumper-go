package phpsession

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// payload mirrors Laravel Go's encoded session (go.laravel.com/session).
type payload struct {
	Token       string         `json:"token"`
	Data        map[string]any `json:"data"`
	FlashNew    []string       `json:"flash_new"`
	FlashOld    []string       `json:"flash_old"`
	PreviousURL string         `json:"previous_url"`
}

// Session keys on the PHP side, and the two this package reserves on the Go
// side.
const (
	phpToken    = "_token"
	phpFlash    = "_flash"
	phpPrevious = "_previous"
	// goAuth is Laravel Go's "_auth.web.{id,fingerprint}", nested by dots.
	goAuth = "_auth"
	// stashKey holds the snapshot of the PHP session taken at Read, so Write
	// can tell what Go changed (see [snapshot]).
	stashKey = "_phpsession"
)

// loginKey is PHP's SessionGuard::getName(): login_<guard>_sha1(class).
func loginKey(guard string) string {
	sum := sha1.Sum([]byte(`Illuminate\Auth\SessionGuard`))

	return "login_" + guard + "_" + hex.EncodeToString(sum[:])
}

func passwordKey(guard string) string { return "password_hash_" + guard }

func hmacHex(key []byte, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(value))

	return hex.EncodeToString(mac.Sum(nil))
}

// user is what the translation needs to know about a signed-in user.
type user struct {
	found    bool
	password string
}

// translator converts between the two formats. It is pure: everything it
// needs from the request (users, keys) is passed in.
type translator struct {
	guard string
	// appKey is APP_KEY exactly as PHP's config('app.key') holds it,
	// including any "base64:" prefix; PHP's password_hash_<guard> is an HMAC
	// keyed with that string.
	appKey string
	// goKeys are Laravel Go's decoded keys, current first. Fingerprints and
	// this package's signatures use the current key and accept any.
	goKeys [][]byte
	find   func(id string) (user, error)
}

// Sign and Verify authenticate raw PHP values carried through Laravel Go's
// session, so only values PHP itself stored can come back as PHP values.
func (t translator) Sign(raw string) string {
	return hmacHex(signingKey(t.goKeys[0]), raw)
}

func (t translator) Verify(raw, sig string) bool {
	for _, k := range t.goKeys {
		if hmac.Equal([]byte(hmacHex(signingKey(k), raw)), []byte(sig)) {
			return true
		}
	}

	return false
}

// signingKey derives a key for this package's signatures, separate from the
// keys Laravel uses for encryption and fingerprints.
func signingKey(key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("phpsession/marker"))

	return mac.Sum(nil)
}

func idString(v php.Value) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, v != ""
	case int64:
		return strconv.FormatInt(v, 10), true
	}

	return "", false
}

func stringList(v php.Value) []string {
	a, ok := v.(*php.Array)
	if !ok {
		return nil
	}
	out := make([]string, 0, a.Len())
	for _, e := range a.Values {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}

	return out
}

// snapshot records the PHP session as Read saw it: a hash of how Go sees each
// attribute, the original bytes of attributes JSON can't reproduce exactly,
// and the attribute order. It travels inside Laravel Go's own session data,
// so it survives Regenerate (login) but not Flush or Invalidate.
type snapshot struct {
	Hashes map[string]string    `json:"h"`
	Raws   map[string]signedRaw `json:"r,omitempty"`
	Order  []string             `json:"o"`
}

type signedRaw struct {
	B string `json:"b"` // base64 of the serialized bytes
	S string `json:"s"` // signature
}

func viewHash(v any) string {
	sum := sha256.Sum256([]byte(php.Canonical(v)))

	return hex.EncodeToString(sum[:16])
}

// hidden attributes are never shown to Go: a PHP attribute named like this
// package's own keys would otherwise be taken for them.
func hidden(name string) bool { return name == goAuth || name == stashKey }

// phpView is how Go sees the PHP attribute name (used for change detection).
func (t translator) phpView(name string, v php.Value) any {
	switch name {
	case phpToken:
		if s, ok := v.(string); ok {
			return s
		}
	case phpFlash:
		if a, ok := v.(*php.Array); ok {
			old, _ := a.Get("old")
			nw, _ := a.Get("new")

			return flashJSON(stringList(old), stringList(nw))
		}
	case phpPrevious:
		if a, ok := v.(*php.Array); ok {
			url, _ := a.Get("url")
			s, _ := url.(string)

			return s
		}
	case loginKey(t.guard):
		if id, ok := idString(v); ok {
			return id
		}
	}

	return goValue(name, v, t)
}

func flashJSON(old, nw []string) map[string]any {
	return map[string]any{"old": strs(old), "new": strs(nw)}
}

// fromPHP turns PHP session attributes into Laravel Go's payload.
func (t translator) fromPHP(attrs *php.Array) (payload, error) {
	p := payload{Data: map[string]any{}, FlashNew: []string{}, FlashOld: []string{}}
	snap := snapshot{Hashes: map[string]string{}, Raws: map[string]signedRaw{}}
	login, pwKey := loginKey(t.guard), passwordKey(t.guard)

	for i, k := range attrs.Keys {
		name, v := k.String(), attrs.Values[i]
		raw := rawAt(attrs, i)
		view := t.phpView(name, v)
		snap.Order = append(snap.Order, name)
		snap.Hashes[name] = viewHash(view)
		keepRaw := hidden(name) || name == phpPrevious || name == login || name == pwKey
		if !keepRaw {
			fresh, err := php.Encode(t.fromView(name, view))
			keepRaw = err != nil || string(fresh) != raw
		}
		if keepRaw && raw != "" {
			snap.Raws[name] = signedRaw{B: base64.StdEncoding.EncodeToString([]byte(raw)), S: t.Sign(raw)}
		}

		switch {
		case hidden(name):
			continue
		case name == phpToken:
			if s, ok := view.(string); ok {
				p.Token = s

				continue
			}
		case name == phpFlash:
			if a, ok := v.(*php.Array); ok {
				old, _ := a.Get("old")
				nw, _ := a.Get("new")
				p.FlashOld, p.FlashNew = stringList(old), stringList(nw)

				continue
			}
		case name == phpPrevious:
			if s, ok := view.(string); ok {
				p.PreviousURL = s

				continue
			}
		}
		p.Data[name] = goValue(name, v, t)
	}
	p.Data[stashKey] = toMap(snap)

	if err := t.vouch(attrs, &p); err != nil {
		return p, err
	}

	return p, nil
}

// vouch turns a PHP login into a Laravel Go login when the user exists and
// the session's password hash still matches. Otherwise Go treats the request
// as a guest and leaves the PHP login keys alone, so PHP keeps the user signed
// in; Laravel Go's guard never sees a login it would reject (and destroy).
func (t translator) vouch(attrs *php.Array, p *payload) error {
	idv, ok := attrs.Get(loginKey(t.guard))
	if !ok {
		return nil
	}
	id, ok := idString(idv)
	if !ok {
		return nil
	}
	u, err := t.find(id)
	if err != nil {
		return err
	}
	if !u.found || u.password == "" {
		return nil
	}
	if stored, ok := attrs.Get(passwordKey(t.guard)); ok {
		s, _ := stored.(string)
		if !hmac.Equal([]byte(s), []byte(hmacHex([]byte(t.appKey), u.password))) && !hmac.Equal([]byte(s), []byte(u.password)) {
			return nil
		}
	}

	delete(p.Data, loginKey(t.guard))
	delete(p.Data, passwordKey(t.guard))
	p.Data[goAuth] = map[string]any{"web": map[string]any{
		"id":          id,
		"fingerprint": hmacHex(t.goKeys[0], u.password),
	}}

	return nil
}

// goUserID returns Laravel Go's signed-in user id from data, or "".
func goUserID(data map[string]any) string {
	a, _ := data[goAuth].(map[string]any)
	w, _ := a["web"].(map[string]any)
	switch id := w["id"].(type) {
	case string:
		return id
	case json.Number:
		return id.String()
	}

	return ""
}

// entry is one top-level PHP attribute to write.
type entry struct {
	value php.Value
	raw   string // the original serialized bytes, when kept unchanged
}

// toPHP turns Laravel Go's payload back into PHP attributes with a
// three-way merge between what Read saw (the snapshot), what Go holds now,
// and what Redis holds now (current, nil if none):
//
//   - Go left it unchanged: keep Redis' current value byte for byte (PHP may
//     have changed it meanwhile), else the snapshot's bytes.
//   - Go changed or added it: write Go's value.
//   - Go removed it: drop it.
//   - PHP added it after Go's read: keep it.
//
// Without a snapshot (a new session, or one Go flushed), Go's view is the
// whole session.
func (t translator) toPHP(p payload, current *php.Array) (*php.Array, error) {
	if current == nil {
		current = &php.Array{}
	}
	snap := fromMap(p.Data[stashKey])
	userID := goUserID(p.Data)
	login, pwKey := loginKey(t.guard), passwordKey(t.guard)

	goView := func(name string) (any, bool) {
		switch {
		case hidden(name):
			return nil, false
		case name == phpToken:
			return p.Token, true
		case name == phpFlash:
			return flashJSON(p.FlashOld, p.FlashNew), true
		case name == phpPrevious:
			return p.PreviousURL, p.PreviousURL != ""
		case name == login && userID != "":
			return userID, true
		case name == login:
			v, ok := p.Data[login]
			if !ok {
				return nil, false
			}
			id, _ := idString(php.FromJSON(v, t))

			return id, true
		case name == pwKey && userID != "":
			return nil, false // derived from the login below
		}
		v, ok := p.Data[name]

		return v, ok
	}

	fromCurrent := func(name string) (entry, bool) {
		i := current.Index(php.StrKey(name))
		if i < 0 {
			return entry{}, false
		}

		return entry{value: current.Values[i], raw: rawAt(current, i)}, true
	}
	fromSnapshot := func(name string) (entry, bool) {
		if snap == nil {
			return entry{}, false
		}
		r, ok := snap.Raws[name]
		if !ok {
			return entry{}, false
		}
		b, err := base64.StdEncoding.DecodeString(r.B)
		if err != nil || !t.Verify(string(b), r.S) {
			return entry{}, false
		}
		v, err := php.Decode(b)
		if err != nil {
			return entry{}, false
		}

		return entry{value: v, raw: string(b)}, true
	}

	want := map[string]entry{}
	decide := func(name string) {
		if _, done := want[name]; done || (name == pwKey && userID != "") {
			return
		}
		if hidden(name) {
			if e, ok := fromCurrent(name); ok {
				want[name] = e
			} else if e, ok := fromSnapshot(name); ok {
				want[name] = e
			}

			return
		}
		gv, goHas := goView(name)
		snapHash, snapHas := "", false
		if snap != nil {
			snapHash, snapHas = snap.Hashes[name]
		}
		switch {
		case goHas && snapHas && viewHash(gv) == snapHash:
			if e, ok := fromCurrent(name); ok {
				want[name] = e
			} else if e, ok := fromSnapshot(name); ok {
				want[name] = e
			} else {
				want[name] = entry{value: t.fromView(name, gv)}
			}
		case goHas:
			if e, ok := fromCurrent(name); ok && viewHash(t.phpView(name, e.value)) == viewHash(gv) {
				want[name] = e
			} else {
				want[name] = entry{value: t.fromView(name, gv)}
			}
		case snap != nil && !snapHas:
			if e, ok := fromCurrent(name); ok {
				want[name] = e // PHP added it after Go's read
			}
		}
	}

	var order []string
	for _, k := range current.Keys {
		order = append(order, k.String())
	}
	if snap != nil {
		order = append(order, snap.Order...)
	}
	var goKeys []string
	for k := range p.Data {
		goKeys = append(goKeys, k)
	}
	slices.Sort(goKeys)
	order = append(order, phpToken)
	order = append(order, goKeys...)
	order = append(order, phpPrevious, phpFlash, login)
	for _, name := range order {
		decide(name)
	}

	if userID != "" {
		sameUser := snap != nil && snap.Hashes[login] == viewHash(userID)
		var e entry
		var ok bool
		if sameUser {
			if e, ok = fromCurrent(pwKey); !ok {
				e, ok = fromSnapshot(pwKey)
			}
		}
		if !ok {
			u, err := t.find(userID)
			if err != nil {
				return nil, err
			}
			if u.found && u.password != "" {
				e, ok = entry{value: hmacHex([]byte(t.appKey), u.password)}, true
			}
		}
		if ok {
			want[pwKey] = e
			order = append(order, pwKey)
		}
	}

	out := &php.Array{Raws: []string{}}
	emitted := map[string]bool{}
	for _, name := range order {
		e, ok := want[name]
		if !ok || emitted[name] {
			continue
		}
		emitted[name] = true
		out.Keys = append(out.Keys, php.StrKey(name))
		out.Values = append(out.Values, e.value)
		out.Raws = append(out.Raws, e.raw)
	}

	return out, nil
}

// fromView builds the PHP value for name from how Go sees it.
func (t translator) fromView(name string, view any) php.Value {
	switch name {
	case phpToken:
		s, _ := view.(string)

		return s
	case phpFlash:
		m, _ := view.(map[string]any)
		flash := &php.Array{}
		flash.Set(php.StrKey("old"), list(anyStrings(m["old"])))
		flash.Set(php.StrKey("new"), list(anyStrings(m["new"])))

		return flash
	case phpPrevious:
		prev := &php.Array{}
		s, _ := view.(string)
		prev.Set(php.StrKey("url"), s)

		return prev
	case loginKey(t.guard):
		if s, ok := view.(string); ok {
			return idValue(s)
		}
	}

	return phpValue(name, view, t)
}

func rawAt(a *php.Array, i int) string {
	if a.Raws == nil {
		return ""
	}

	return a.Raws[i]
}

// idValue stores a numeric id as a PHP int (what Eloquent's getAuthIdentifier
// returns for integer keys) and anything else (ULID, UUID) as a string.
func idValue(id string) php.Value {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil && strconv.FormatInt(n, 10) == id {
		return n
	}

	return id
}

func strs(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}

	return out
}

func anyStrings(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}

		return out
	}

	return nil
}

func list(in []string) *php.Array {
	a := &php.Array{}
	for i, s := range in {
		a.Set(php.IntKey(int64(i)), s)
	}

	return a
}

func toMap(s snapshot) map[string]any {
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)

	return m
}

func fromMap(v any) *snapshot {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var s snapshot
	if json.Unmarshal(b, &s) != nil || s.Hashes == nil {
		return nil
	}

	return &s
}

// decodePayload parses Laravel Go's JSON payload keeping numbers exact.
func decodePayload(b []byte) (payload, error) {
	var p payload
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&p); err != nil {
		return p, err
	}
	if p.Data == nil {
		p.Data = map[string]any{}
	}

	return p, nil
}
