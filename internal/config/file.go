package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"
)

func loadConfigFile[T any](path string, flags *flag.FlagSet, cfg *T) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	if values == nil {
		return errors.New("expected a JSON object")
	}

	specified := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { specified[f.Name] = true })
	value := reflect.ValueOf(cfg).Elem()
	for _, field := range reflect.VisibleFields(value.Type()) {
		key := field.Tag.Get("json")
		raw, ok := values[key]
		flagName, _, _ := strings.Cut(field.Tag.Get("flag"), ",")
		if key == "" || !ok || specified[flagName] || string(raw) == "null" {
			continue
		}
		if err := setFileValue(value.FieldByIndex(field.Index), raw); err != nil {
			return fmt.Errorf("field %q: %w", key, err)
		}
	}
	return nil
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
