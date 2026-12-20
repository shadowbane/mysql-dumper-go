package phpsession

import (
	"bytes"
	"encoding/json"

	"github.com/shadowbane/laravel-go-phpsession/internal/php"
)

// inertiaKey holds the Inertia adapters' session data on both sides:
// inertia.clear_history, inertia.preserve_fragment and inertia.flash_data.
//
// Both adapters use the same keys, but store flash data differently:
//
//	PHP (inertia-laravel):  ['toast' => ['type' => 'ok']]
//	Laravel Go (inertia):   {"toast": "{\"type\":\"ok\"}"}   one JSON string per key
const (
	inertiaKey   = "inertia"
	flashDataKey = "flash_data"
)

// phpInertiaToGo is how Laravel Go sees PHP's inertia attribute.
func phpInertiaToGo(v php.Value, s php.Signer) any {
	m, ok := php.ToJSON(v, s).(map[string]any)
	if !ok {
		return php.ToJSON(v, s)
	}
	if data, ok := m[flashDataKey].(map[string]any); ok {
		encoded := make(map[string]any, len(data))
		for k, val := range data {
			b, err := json.Marshal(val)
			if err != nil {
				return m
			}
			encoded[k] = string(b)
		}
		m[flashDataKey] = encoded
	}

	return m
}

// goInertiaToPHP is how PHP should store Laravel Go's inertia value.
func goInertiaToPHP(v any, s php.Signer) php.Value {
	m, ok := v.(map[string]any)
	if !ok {
		return php.FromJSON(v, s)
	}
	data, ok := m[flashDataKey].(map[string]any)
	if !ok {
		return php.FromJSON(v, s)
	}
	decoded := make(map[string]any, len(data))
	for k, val := range data {
		str, isString := val.(string)
		if !isString {
			decoded[k] = val

			continue
		}
		dec := json.NewDecoder(bytes.NewReader([]byte(str)))
		dec.UseNumber()
		var out any
		if err := dec.Decode(&out); err != nil {
			out = str
		}
		decoded[k] = out
	}
	copied := make(map[string]any, len(m))
	for k, val := range m {
		copied[k] = val
	}
	copied[flashDataKey] = decoded

	return php.FromJSON(copied, s)
}
