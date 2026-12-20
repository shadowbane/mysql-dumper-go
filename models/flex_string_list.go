package models

import (
	"database/sql/driver"
	"encoding/json"
	"strings"
)

// FlexStringList stores a slice of strings in a JSON column while gracefully
// scanning both JSON arrays (["a","b"]) and JSON-encoded/plain comma-separated
// strings ("a, b") written by legacy PHP code.
type FlexStringList []string

func (l FlexStringList) Value() (driver.Value, error) {
	if l == nil {
		return nil, nil
	}
	b, err := json.Marshal([]string(l))
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (l *FlexStringList) Scan(src any) error {
	if src == nil {
		*l = nil
		return nil
	}
	var raw string
	switch v := src.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		*l = nil
		return nil
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		*l = nil
		return nil
	}

	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		*l = cleanStrings(arr)
		return nil
	}

	var single string
	if err := json.Unmarshal([]byte(raw), &single); err == nil {
		*l = splitComma(single)
		return nil
	}

	*l = splitComma(raw)
	return nil
}

func (l FlexStringList) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(l))
}

func (l *FlexStringList) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		*l = nil
		return nil
	}
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*l = cleanStrings(arr)
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*l = splitComma(single)
		return nil
	}
	*l = nil
	return nil
}

func splitComma(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return cleanStrings(strings.Split(s, ","))
}

func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
