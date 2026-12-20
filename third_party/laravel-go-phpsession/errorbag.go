package phpsession

import (
	"bytes"
	"slices"
	"strconv"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// errorsKey holds flashed validation errors on both sides: a ViewErrorBag
// object in PHP, {bag: [{Field, Messages}]} in Laravel Go.
const errorsKey = "errors"

const (
	viewErrorBag = `Illuminate\Support\ViewErrorBag`
	messageBag   = `Illuminate\Support\MessageBag`
	protected    = "\x00*\x00"
)

// phpErrorsToGo converts a PHP ViewErrorBag into Laravel Go's error bags.
func phpErrorsToGo(v php.Value) (map[string]any, bool) {
	raw, ok := v.(php.Raw)
	if !ok {
		return nil, false
	}
	class, props, err := php.DecodeObject(raw)
	if err != nil || class != viewErrorBag {
		return nil, false
	}
	bagsValue, _ := props.Get(protected + "bags")
	bags, ok := bagsValue.(*php.Array)
	if !ok {
		return nil, false
	}

	out := map[string]any{}
	for i, name := range bags.Keys {
		bagRaw, ok := bags.Values[i].(php.Raw)
		if !ok {
			return nil, false
		}
		class, bagProps, err := php.DecodeObject(bagRaw)
		if err != nil || class != messageBag {
			return nil, false
		}
		messagesValue, _ := bagProps.Get(protected + "messages")
		messages, ok := messagesValue.(*php.Array)
		if !ok {
			return nil, false
		}
		fields := make([]any, 0, messages.Len())
		for j, field := range messages.Keys {
			fields = append(fields, map[string]any{
				"Field":    field.String(),
				"Messages": strs(stringList(messages.Values[j])),
			})
		}
		out[name.String()] = fields
	}

	return out, true
}

// goErrorsToPHP converts Laravel Go's error bags into a PHP ViewErrorBag, so
// PHP views can call $errors->first('email').
func goErrorsToPHP(v any) (php.Value, bool) {
	bags, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	names := make([]string, 0, len(bags))
	for name := range bags {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == "default":
			return -1
		case b == "default":
			return 1
		case a < b:
			return -1
		}

		return 1
	})

	var b bytes.Buffer
	b.WriteString(`O:` + strconv.Itoa(len(viewErrorBag)) + `:"` + viewErrorBag + `":1:{`)
	b.Write(php.EncodeString(protected + "bags"))
	b.WriteString(`a:` + strconv.Itoa(len(names)) + `:{`)
	for _, name := range names {
		fields, ok := bags[name].([]any)
		if !ok {
			return nil, false
		}
		messages := &php.Array{}
		for _, f := range fields {
			fe, ok := f.(map[string]any)
			field, okField := fe["Field"].(string)
			list, okList := fe["Messages"].([]any)
			if !ok || !okField || !okList {
				return nil, false
			}
			msgs := &php.Array{}
			for i, m := range list {
				s, ok := m.(string)
				if !ok {
					return nil, false
				}
				msgs.Set(php.IntKey(int64(i)), s)
			}
			messages.Set(php.StrKey(field), msgs)
		}
		encoded, err := php.Encode(messages)
		if err != nil {
			return nil, false
		}
		b.Write(php.EncodeString(name))
		b.WriteString(`O:` + strconv.Itoa(len(messageBag)) + `:"` + messageBag + `":2:{`)
		b.Write(php.EncodeString(protected + "messages"))
		b.Write(encoded)
		b.Write(php.EncodeString(protected + "format"))
		b.Write(php.EncodeString(":message"))
		b.WriteString(`}`)
	}
	b.WriteString(`}}`)

	return php.Raw(b.String()), true
}

// goValue is how Laravel Go sees the PHP attribute name.
func goValue(name string, v php.Value, s php.Signer) any {
	switch name {
	case errorsKey:
		if g, ok := phpErrorsToGo(v); ok {
			return g
		}
	case inertiaKey:
		return phpInertiaToGo(v, s)
	}

	return php.ToJSON(v, s)
}

// phpValue is how PHP should store Laravel Go's value for name.
func phpValue(name string, v any, s php.Signer) php.Value {
	switch name {
	case errorsKey:
		if p, ok := goErrorsToPHP(v); ok {
			return p
		}
	case inertiaKey:
		return goInertiaToPHP(v, s)
	}

	return php.FromJSON(v, s)
}
