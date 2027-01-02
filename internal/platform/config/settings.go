package config

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Setting struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Source string `json:"source"`
}

var secretSettings = []string{
	"PITAYA_AUTH_ACCESS_TOKEN_SECRET",
	"PITAYA_VAULT_KEY_SECRET",
	"PITAYA_DATABASE_URL",
	"PITAYA_STORAGE_ACCESS_KEY",
	"PITAYA_STORAGE_SECRET_KEY",
	"PITAYA_MAIL_PASSWORD",
	"PITAYA_MAIL_RESEND_API_KEY",
	"PITAYA_GITHUB_CLIENT_SECRET",
	"PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY",
	"PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET",
	"PITAYA_DEVOPS_DISCORD_WEBHOOK_URL",
}

func describeSettings(cfg *Config, lookup lookupFunc, applied map[string]string) []Setting {
	settings := envSettings(reflect.ValueOf(cfg).Elem(), "PITAYA_", lookup, applied)
	settings = append(settings, storageSettings(cfg, lookup)...)
	slices.SortFunc(settings, func(a, b Setting) int { return strings.Compare(a.Name, b.Name) })
	for i := range settings {
		if slices.Contains(secretSettings, settings[i].Name) && settings[i].Value != "" {
			settings[i].Value = "***"
		}
	}
	return settings
}

func envSettings(value reflect.Value, prefix string, lookup lookupFunc, applied map[string]string) []Setting {
	var settings []Setting
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if nested := field.Tag.Get("envPrefix"); nested != "" {
			settings = append(settings, envSettings(value.Field(i), prefix+nested, lookup, applied)...)
			continue
		}
		name := field.Tag.Get("env")
		if name == "" || name == "-" {
			continue
		}
		full := prefix + name
		settings = append(settings, Setting{
			Name:   full,
			Value:  formatSetting(value.Field(i)),
			Source: settingSource(full, strings.TrimPrefix(full, "PITAYA_"), lookup, applied),
		})
	}
	return settings
}

func storageSettings(cfg *Config, lookup lookupFunc) []Setting {
	items := []struct {
		name  string
		value string
	}{
		{"PITAYA_STORAGE_BACKEND", cfg.S3.Backend},
		{"PITAYA_STORAGE_PATH", cfg.S3.Path},
		{"PITAYA_STORAGE_ENDPOINT", cfg.S3.Endpoint},
		{"PITAYA_STORAGE_ACCESS_KEY", cfg.S3.AccessKey},
		{"PITAYA_STORAGE_SECRET_KEY", cfg.S3.SecretKey},
		{"PITAYA_STORAGE_BUCKET", cfg.S3.Bucket},
		{"PITAYA_STORAGE_REGION", cfg.S3.Region},
		{"PITAYA_STORAGE_MAX_CONCURRENT_REQUESTS", strconv.Itoa(cfg.S3.MaxConcurrentRequests)},
	}
	settings := make([]Setting, 0, len(items))
	for _, item := range items {
		settings = append(settings, Setting{
			Name:   item.name,
			Value:  item.value,
			Source: settingSource(item.name, strings.TrimPrefix(item.name, "PITAYA_"), lookup, nil),
		})
	}
	return settings
}

func settingSource(full string, short string, lookup lookupFunc, applied map[string]string) string {
	if path, ok := lookup(full + "_FILE"); ok && strings.TrimSpace(path) != "" {
		return "file"
	}
	if _, ok := lookup(full); ok {
		return "env"
	}
	if full == "PITAYA_SERVER_PORT" {
		if _, ok := lookup("PORT"); ok {
			return "env"
		}
	}
	if source, ok := applied[short]; ok {
		return source
	}
	return "default"
}

func formatSetting(value reflect.Value) string {
	switch value.Kind() {
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return strconv.FormatBool(value.Bool())
	case reflect.Int, reflect.Int32, reflect.Int64:
		if value.Type() == reflect.TypeOf(time.Duration(0)) {
			return value.Interface().(time.Duration).String()
		}
		return strconv.FormatInt(value.Int(), 10)
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(value.Float(), 'f', -1, 64)
	case reflect.Slice:
		parts := make([]string, value.Len())
		for i := range parts {
			parts[i] = fmt.Sprint(value.Index(i).Interface())
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(value.Interface())
	}
}
