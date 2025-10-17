package utils

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

//--------------------------------------------------------------------------------------|

func GetClientIP(r *http.Request) string {
	host := r.RemoteAddr
	if colon := strings.LastIndex(host, ":"); colon != -1 {
		host = host[:colon]
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		host = strings.TrimSpace(parts[0])
	}
	return host
}

//--------------------------------------------------------------------------------------|

func Getenv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|

func GetIntEnv(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|

func GetDurationEnv(key string, defaultVal time.Duration) time.Duration {
	if val := os.Getenv(key); val != "" {
		if d, err := time.ParseDuration(val); err == nil {
			return d
		}
	}
	return defaultVal
}

//--------------------------------------------------------------------------------------|

func NormalizePath(path string) string {
	if path == "" {
		return "/"
	}
	if len(path) > 1 && path[len(path)-1] == '/' {
		return path[:len(path)-1]
	}
	return path
}

//--------------------------------------------------------------------------------------|

func MapFormValues(values url.Values, dst any) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("dst must be a non-nil pointer")
	}
	v = v.Elem()
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		formKey := field.Tag.Get("form")
		if formKey == "" {
			formKey = field.Name
		}

		vals, ok := values[formKey]
		if !ok || len(vals) == 0 {
			continue
		}

		f := v.Field(i)
		if !f.CanSet() {
			continue
		}

		switch f.Kind() {
		case reflect.String:
			f.SetString(vals[0])
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if n, err := strconv.ParseInt(vals[0], 10, 64); err == nil {
				f.SetInt(n)
			}
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			if n, err := strconv.ParseUint(vals[0], 10, 64); err == nil {
				f.SetUint(n)
			}
		case reflect.Bool:
			if b, err := strconv.ParseBool(vals[0]); err == nil {
				f.SetBool(b)
			}
		case reflect.Float32, reflect.Float64:
			if fVal, err := strconv.ParseFloat(vals[0], 64); err == nil {
				f.SetFloat(fVal)
			}
		}
	}
	return nil
}
