package config

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"time"
)

func loadConfigFile(path string) (map[string]json.RawMessage, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return nil, err
	}
	if values == nil {
		return nil, errors.New("expected a JSON object")
	}
	return values, nil
}

func setFileValue(field reflect.Value, raw json.RawMessage) error {
	if field.Type() != reflect.TypeOf(time.Duration(0)) {
		return json.Unmarshal(raw, field.Addr().Interface())
	}
	text := string(raw)
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
	}
	duration, err := parseDuration(text)
	if err != nil {
		return err
	}
	field.SetInt(int64(duration))
	return nil
}
