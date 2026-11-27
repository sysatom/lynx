package store

import (
	"encoding/json"

	"github.com/bytedance/sonic"
)

func payloadMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	if err := sonic.Unmarshal(raw, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func payloadRaw(m map[string]any) json.RawMessage {
	if m == nil {
		return json.RawMessage(`{}`)
	}
	b, err := sonic.Marshal(m)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return b
}

func defMap(def any) map[string]any {
	raw, err := sonic.Marshal(def)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := sonic.Unmarshal(raw, &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func defFromMap[T any](m map[string]any) (T, error) {
	var zero T
	raw, err := sonic.Marshal(m)
	if err != nil {
		return zero, err
	}
	var out T
	if err := sonic.Unmarshal(raw, &out); err != nil {
		return zero, err
	}
	return out, nil
}
