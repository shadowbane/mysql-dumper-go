package phpsession

import (
	"context"
	"encoding/json"
	"testing"
)

func testRemember(token string) remember {
	return remember{guard: "web", appKey: testAppKey, find: func(_ context.Context, id string) (account, error) {
		if id != testUserID {
			return account{}, nil
		}

		return account{found: true, password: testHash, token: token}, nil
	}}
}

func TestRecallerNameMatchesPHP(t *testing.T) {
	// sha1('Illuminate\Auth\SessionGuard'), as PHP's getRecallerName() builds it.
	if got := recallerName("web"); got != "remember_web_59ba36addc2b2f9401580f014c7f58ea4e30989d" {
		t.Errorf("recallerName = %s", got)
	}
}

func TestPHPRecallerBecomesGoCookie(t *testing.T) {
	m := testRemember("tok60")
	keys := [][]byte{goKey}
	phpHash := hmacHex([]byte(testAppKey), testHash)

	value, err := m.toGo(context.Background(), testUserID+"|tok60|"+phpHash, keys)
	if err != nil || value == "" {
		t.Fatalf("valid recaller rejected: %q %v", value, err)
	}
	var g goRemembered
	_ = json.Unmarshal([]byte(value), &g)
	if g.ID != testUserID || g.Token != "tok60" || g.Fingerprint != hmacHex(goKey, testHash) {
		t.Errorf("go cookie = %+v", g)
	}

	// Older Laravel stored the raw hash.
	if v, _ := m.toGo(context.Background(), testUserID+"|tok60|"+testHash, keys); v == "" {
		t.Error("raw password hash rejected")
	}

	for name, in := range map[string]string{
		"wrong token":    testUserID + "|other|" + phpHash,
		"wrong hash":     testUserID + "|tok60|" + hmacHex([]byte("other"), testHash),
		"unknown user":   "nobody|tok60|" + phpHash,
		"two segments":   testUserID + "|tok60",
		"empty token":    testUserID + "||" + phpHash,
		"not a recaller": "garbage",
	} {
		if v, err := m.toGo(context.Background(), in, keys); v != "" || err != nil {
			t.Errorf("%s: accepted (%q, %v)", name, v, err)
		}
	}

	// A user without a remember token (logged out everywhere) can't be restored.
	if v, _ := testRemember("").toGo(context.Background(), testUserID+"||"+phpHash, keys); v != "" {
		t.Error("empty stored token matched")
	}
}

func TestGoCookieBecomesPHPRecaller(t *testing.T) {
	m := testRemember("tok60")
	b, _ := json.Marshal(goRemembered{ID: testUserID, Token: "tok60", Fingerprint: "x"})
	got, err := m.toPHP(context.Background(), string(b))
	if err != nil || got != testUserID+"|tok60|"+hmacHex([]byte(testAppKey), testHash) {
		t.Errorf("toPHP = %q, %v", got, err)
	}
	if got, _ := m.toPHP(context.Background(), "not json"); got != "" {
		t.Errorf("garbage became %q", got)
	}
}
