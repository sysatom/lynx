package connector

import (
	"encoding/json"

	"github.com/bytedance/sonic"
)

// DecodeCursor unmarshals a saved cursor into the connector's cursor
// type. An empty cursor leaves dst untouched.
func DecodeCursor(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return sonic.Unmarshal(raw, dst)
}

// EncodeCursor marshals a connector cursor for persistence.
func EncodeCursor(v any) (json.RawMessage, error) {
	return sonic.Marshal(v)
}
