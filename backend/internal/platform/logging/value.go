package logging

import (
	"fmt"
	"log/slog"
	"reflect"
	"time"
)

func safeValue(v slog.Value) slog.Value {
	if v.Kind() == slog.KindString {
		return slog.StringValue(scrub(v.String()))
	}
	if v.Kind() == slog.KindAny {
		return safeAny(v.Any())
	}
	return v
}

func safeAny(x any) slog.Value {
	if plain, ok := plainValue(x); ok {
		return slog.AnyValue(plain)
	}
	list := reflect.ValueOf(x)
	if kind := list.Kind(); (kind == reflect.Slice || kind == reflect.Array) && list.Type().Elem().Kind() != reflect.Uint8 {
		out := make([]any, list.Len())
		for i := range out {
			plain, ok := plainValue(list.Index(i).Interface())
			if !ok {
				return typeName(x)
			}
			out[i] = plain
		}
		return slog.AnyValue(out)
	}
	return typeName(x)
}

func typeName(x any) slog.Value { return slog.StringValue(fmt.Sprintf("%T", x)) }

func plainValue(x any) (any, bool) {
	if x == nil {
		return nil, true
	}
	v := reflect.ValueOf(x)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return nil, true
	}
	switch t := x.(type) {
	case slog.LogValuer:
		resolved := slog.AnyValue(t).Resolve()
		if resolved.Kind() == slog.KindAny {
			return plainValue(resolved.Any())
		}
		return safeValue(resolved).Any(), true
	case time.Time:
		return t, true
	case *time.Time:
		return *t, true
	case error:
		return SafeError(t), true
	case fmt.Stringer:
		return scrub(t.String()), true
	}
	switch {
	case v.Kind() == reflect.Bool:
		return v.Bool(), true
	case v.CanInt():
		return v.Int(), true
	case v.CanUint():
		return v.Uint(), true
	case v.CanFloat():
		return v.Float(), true
	case v.Kind() == reflect.String:
		return scrub(v.String()), true
	case v.Kind() == reflect.Pointer:
		return plainValue(v.Elem().Interface())
	default:
		return nil, false
	}
}
