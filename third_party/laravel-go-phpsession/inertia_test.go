package phpsession

import (
	"testing"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// PHP's inertia-laravel flash data, as Middleware::reflash() stores it.
const phpInertia = `a:2:{s:13:"clear_history";b:1;s:10:"flash_data";a:1:{s:5:"toast";a:2:{s:4:"type";s:2:"ok";s:5:"count";i:2;}}}`

func TestInertiaFlashDataBecomesGoFormat(t *testing.T) {
	tr := testTranslator(nil)
	current := phpSession(t, ps("inertia")+phpInertia, 1)
	p, err := tr.fromPHP(current)
	if err != nil {
		t.Fatal(err)
	}
	in, _ := p.Data["inertia"].(map[string]any)
	if in["clear_history"] != true {
		t.Errorf("clear_history = %#v", in["clear_history"])
	}
	data, _ := in["flash_data"].(map[string]any)
	if data["toast"] != `{"count":2,"type":"ok"}` {
		t.Errorf("flash_data.toast = %#v, want a JSON string", data["toast"])
	}

	// Unchanged by Go: PHP's bytes come back as they were.
	attrs, _ := tr.toPHP(roundTrip(t, tr, p, current), current)
	got, _ := attrs.Get("inertia")
	out, _ := php.Encode(got)
	if string(out) != phpInertia {
		t.Errorf("unchanged inertia data rewritten:\n got %s\nwant %s", out, phpInertia)
	}
}

func TestGoInertiaFlashDataBecomesPHPFormat(t *testing.T) {
	tr := testTranslator(nil)
	p := payload{Token: "t", Data: map[string]any{"inertia": map[string]any{
		"flash_data": map[string]any{"toast": `{"type":"ok","count":2}`, "note": "not json"},
	}}}
	attrs, err := tr.toPHP(roundTrip(t, tr, p, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	in, _ := attrs.Get("inertia")
	data, _ := in.(*php.Array).Get("flash_data")
	toast, _ := data.(*php.Array).Get("toast")
	typ, _ := toast.(*php.Array).Get("type")
	count, _ := toast.(*php.Array).Get("count")
	if typ != "ok" || count != int64(2) {
		t.Errorf("toast = %#v", toast)
	}
	if note, _ := data.(*php.Array).Get("note"); note != "not json" {
		t.Errorf("non-JSON value = %#v", note)
	}
}
