package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Env struct {
	lookup   func(string) (string, bool)
	problems []error
}

func NewEnv() *Env {
	return &Env{lookup: os.LookupEnv}
}

func FromMap(m map[string]string) *Env {
	return &Env{lookup: func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}}
}

func (e *Env) get(key string) (string, bool) {
	v, ok := e.lookup(key)
	return v, ok && v != ""
}

func (e *Env) String(key string) string {
	v, ok := e.get(key)
	if !ok {
		e.problems = append(e.problems, fmt.Errorf("缺少必填的環境變數 %s", key))
	}
	return v
}

func (e *Env) StringOr(key, def string) string {
	if v, ok := e.get(key); ok {
		return v
	}
	return def
}

func (e *Env) Int(key string, def int) int {
	return parse(e, key, def, strconv.Atoi)
}

func (e *Env) Int32(key string, def int32) int32 {
	return parse(e, key, def, func(raw string) (int32, error) {
		value, err := strconv.ParseInt(raw, 10, 32)
		return int32(value), err //nolint:gosec // ParseInt with bitSize 32 bounds the value
	})
}

func (e *Env) Duration(key string, def time.Duration) time.Duration {
	return parse(e, key, def, time.ParseDuration)
}

func (e *Env) Bool(key string, def bool) bool {
	return parse(e, key, def, strconv.ParseBool)
}

func parse[T any](e *Env, key string, def T, fn func(string) (T, error)) T {
	raw, ok := e.get(key)
	if !ok {
		return def
	}
	v, err := fn(raw)
	if err != nil {
		e.problems = append(e.problems, fmt.Errorf("環境變數 %s 的值 %q 格式錯誤：%w", key, raw, err))
		return def
	}
	return v
}

func (e *Env) RequiredBool(key string) bool {
	raw := e.String(key)
	if raw == "" {
		return false
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		e.problems = append(e.problems, fmt.Errorf("環境變數 %s 的值 %q 格式錯誤：%w", key, raw, err))
	}
	return v
}

func (e *Env) List(key string) []string {
	raw, ok := e.get(key)
	if !ok {
		return nil
	}
	var out []string
	for _, v := range strings.Split(raw, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (e *Env) Fail(format string, args ...any) {
	e.problems = append(e.problems, fmt.Errorf(format, args...))
}

func (e *Env) Err() error {
	return errors.Join(e.problems...)
}
