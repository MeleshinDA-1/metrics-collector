// Пакет config читает настройки агента и сервера из флагов и переменных окружения.
package config

import (
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// ParseConfig применяет настройки в порядке приоритета: окружение, флаги, JSON, значения по умолчанию.
// T должен быть структурой с экспортированными полями
// string, int, bool или time.Duration и тегами flag вида "name,default=value".
// Длительности задаются целыми секундами или строками длительности Go.
// Ограничения приложения не проверяются.
func ParseConfig[T any](args []string) (T, error) {
	var cfg T
	variables := env.ToMap(os.Environ())
	if file := variables["STORE_FILE"]; file != "" {
		variables["FILE_STORAGE_PATH"] = file
	}

	typeValue := reflect.TypeOf(cfg)
	flagSet := flag.NewFlagSet(typeValue.Name(), flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	fields := reflect.VisibleFields(typeValue)
	tags := make([]flagTag, len(fields))
	flagValues := make(map[string]string)
	for i, field := range fields {
		tag, err := parseTagFlagForConfig(field)
		if err != nil {
			return cfg, err
		}
		tags[i] = tag
		recordValue := func(value string) error {
			flagValues[tag.name] = value
			return nil
		}
		if field.Type.Kind() == reflect.Bool {
			flagSet.BoolFunc(tag.name, field.Tag.Get("usage"), recordValue)
		} else {
			flagSet.Func(tag.name, field.Tag.Get("usage"), recordValue)
		}
	}

	var configPath string
	flagSet.StringVar(&configPath, "c", "", "path to the JSON configuration file")
	flagSet.StringVar(&configPath, "config", "", "path to the JSON configuration file")

	if err := flagSet.Parse(args); err != nil {
		return cfg, err
	}
	if path := variables["CONFIG"]; path != "" {
		configPath = path
	}
	fileValues, err := loadConfigFile(configPath)
	if err != nil {
		return cfg, fmt.Errorf("read config %q: %w", configPath, err)
	}

	value := reflect.ValueOf(&cfg).Elem()
	for i, field := range fields {
		destination := value.FieldByIndex(field.Index)
		tag := tags[i]
		envName := field.Tag.Get("env")
		flagValue, hasFlag := flagValues[tag.name]
		jsonKey := field.Tag.Get("json")
		raw := fileValues[jsonKey]
		source := "default"
		switch {
		case variables[envName] != "":
			source = envName
			err = setTextValue(destination, variables[envName], 10)
		case hasFlag:
			source = "-" + tag.name
			err = setTextValue(destination, flagValue, 0)
		case jsonKey != "" && raw != nil && string(raw) != "null":
			source = fmt.Sprintf("field %q in %s", jsonKey, configPath)
			err = setFileValue(destination, raw)
		default:
			err = setTextValue(destination, tag.defaultValue, 10)
		}
		if err != nil {
			return *new(T), fmt.Errorf("%s (%s): %w", field.Name, source, err)
		}
	}

	return cfg, nil
}

func setTextValue(field reflect.Value, text string, integerBase int) error {
	switch field.Type() {
	case reflect.TypeFor[string]():
		field.SetString(text)
	case reflect.TypeFor[time.Duration]():
		duration, err := parseDuration(text)
		if err != nil {
			return err
		}
		field.SetInt(int64(duration))
	case reflect.TypeFor[int]():
		number, err := strconv.ParseInt(text, integerBase, strconv.IntSize)
		if err != nil {
			return err
		}
		field.SetInt(number)
	case reflect.TypeFor[bool]():
		boolean, err := strconv.ParseBool(text)
		if err != nil {
			return err
		}
		field.SetBool(boolean)
	default:
		return fmt.Errorf("unsupported configuration type %v", field.Type())
	}

	return nil
}

func parseDuration(value string) (time.Duration, error) {
	_, err := strconv.ParseInt(value, 10, 64)
	if err == nil {
		return time.ParseDuration(value + "s")
	}

	return time.ParseDuration(value)
}

type flagTag struct {
	name         string
	defaultValue string
}

func parseTagFlagForConfig(field reflect.StructField) (flagTag, error) {
	tagValue := field.Tag.Get("flag")
	paramName, defaultTag, hasSeparator := strings.Cut(tagValue, ",")
	defaultValue, hasDefault := strings.CutPrefix(defaultTag, "default=")
	if !hasSeparator || !hasDefault {
		return flagTag{}, fmt.Errorf(
			"type field %s: invalid flag tag %q; expected format %q",
			field.Name,
			tagValue,
			"<name>,default=<value>",
		)
	}

	return flagTag{
		name:         paramName,
		defaultValue: defaultValue,
	}, nil
}
