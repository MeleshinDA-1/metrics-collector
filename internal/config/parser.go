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
	cfg, err := parseConfigFromFlags[T](args)
	if err != nil {
		return *new(T), err
	}

	if err := parseConfigFromEnv(&cfg); err != nil {
		return *new(T), err
	}

	return cfg, nil
}

func parseConfigFromEnv[T any](cfg *T) error {
	variables := env.ToMap(os.Environ())
	if file := variables["STORE_FILE"]; file != "" {
		variables["FILE_STORAGE_PATH"] = file
	}
	err := env.ParseWithOptions(cfg, env.Options{
		Environment: variables,
		FuncMap: map[reflect.Type]env.ParserFunc{
			reflect.TypeOf(time.Duration(0)): func(s string) (interface{}, error) {
				return parseDuration(s)
			},
		}})
	if err != nil {
		return fmt.Errorf("parse config from environment: %w", err)
	}

	return nil
}

func parseConfigFromFlags[T any](args []string) (T, error) {
	var cfg T

	typeValue := reflect.TypeOf(cfg)
	flagSet := flag.NewFlagSet(typeValue.Name(), flag.ContinueOnError)
	flagSet.SetOutput(io.Discard)

	for _, field := range reflect.VisibleFields(typeValue) {
		if err := registerFlag(flagSet, field, &cfg); err != nil {
			return cfg, err
		}
	}

	var configPath string
	flagSet.StringVar(&configPath, "c", "", "path to the JSON configuration file")
	flagSet.StringVar(&configPath, "config", "", "path to the JSON configuration file")

	if err := flagSet.Parse(args); err != nil {
		return cfg, err
	}
	if path := os.Getenv("CONFIG"); path != "" {
		configPath = path
	}
	if configPath != "" {
		if err := loadConfigFile(configPath, flagSet, &cfg); err != nil {
			return cfg, fmt.Errorf("read config %q: %w", configPath, err)
		}
	}

	return cfg, nil
}

func registerFlag[T any](flagSet *flag.FlagSet, field reflect.StructField, obj *T) error {
	parsedTag, err := parseTagFlagForConfig(field)
	if err != nil {
		return err
	}
	paramName := parsedTag.name
	defaultValue := parsedTag.defaultValue
	usage := parseTagUsageForConfig(field)
	fieldValue := reflect.ValueOf(obj).Elem().FieldByIndex(field.Index)

	switch field.Type {
	case reflect.TypeOf(""):
		flagSet.StringVar(
			fieldValue.Addr().Interface().(*string),
			paramName,
			defaultValue,
			usage,
		)
	case reflect.TypeOf(time.Duration(0)):
		duration, err := parseDuration(defaultValue)
		if err != nil {
			return fmt.Errorf("field %s: parse default duration %q: %w", field.Name, defaultValue, err)
		}
		fieldValue.SetInt(int64(duration))
		flagSet.Func(paramName, usage, func(value string) error {
			duration, err := parseDuration(value)
			if err != nil {
				return err
			}
			fieldValue.SetInt(int64(duration))
			return nil
		})
	case reflect.TypeOf(0):
		value, err := strconv.Atoi(defaultValue)
		if err != nil {
			return fmt.Errorf("field %s: parse default int %q: %w", field.Name, defaultValue, err)
		}
		flagSet.IntVar(
			fieldValue.Addr().Interface().(*int),
			paramName,
			value,
			usage,
		)
	case reflect.TypeOf(false):
		value, err := strconv.ParseBool(defaultValue)
		if err != nil {
			return fmt.Errorf("field %s: parse default bool %q: %w", field.Name, defaultValue, err)
		}
		flagSet.BoolVar(
			fieldValue.Addr().Interface().(*bool),
			paramName,
			value,
			usage,
		)
	default:
		return fmt.Errorf("type %v: unsupported flag field %q", field.Type, field.Name)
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

func parseTagUsageForConfig(field reflect.StructField) string {
	return field.Tag.Get("usage")
}
