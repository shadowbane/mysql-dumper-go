package phpsession

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// phpBag is serialize() of a ViewErrorBag, as PHP 8.5 / Laravel 13 wrote it.
var phpBag = strings.ReplaceAll(`O:31:"Illuminate\Support\ViewErrorBag":1:{s:7:"\0*\0bags";a:1:{s:7:"default";O:29:"Illuminate\Support\MessageBag":2:{s:11:"\0*\0messages";a:2:{s:5:"email";a:2:{i:0;s:17:"The email is bad.";i:1;s:7:"Second.";}s:4:"name";a:1:{i:0;s:14:"Name required.";}}s:9:"\0*\0format";s:8:":message";}}}`, `\0`, "\x00")

func TestViewErrorBagRoundTrip(t *testing.T) {
	g, ok := phpErrorsToGo(php.Raw(phpBag))
	if !ok {
		t.Fatal("not converted")
	}
	got, _ := json.Marshal(g)
	want := `{"default":[{"Field":"email","Messages":["The email is bad.","Second."]},{"Field":"name","Messages":["Name required."]}]}`
	if string(got) != want {
		t.Fatalf("go = %s", got)
	}

	// Through JSON, as the session stores it, and back to PHP's exact bytes.
	var decoded any
	_ = json.Unmarshal(got, &decoded)
	back, ok := goErrorsToPHP(decoded)
	if !ok || string(back.(php.Raw)) != phpBag {
		t.Fatalf("php = %q", back)
	}
}

func TestNonErrorBagValuesAreLeftAlone(t *testing.T) {
	if _, ok := phpErrorsToGo(php.Raw(`O:8:"stdClass":0:{}`)); ok {
		t.Error("stdClass converted")
	}
	if _, ok := goErrorsToPHP(map[string]any{"default": "nope"}); ok {
		t.Error("bad shape converted")
	}
}
