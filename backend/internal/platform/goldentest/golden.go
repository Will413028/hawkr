package goldentest

import (
	"encoding"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

const (
	maxDepth = 8
	idBase   = 0xfff
)

var (
	timeType = reflect.TypeFor[time.Time]()
	rawType  = reflect.TypeFor[json.RawMessage]()
	textType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

type filler struct {
	t   testing.TB
	ids int
	n   int
}

func Fill(t testing.TB, ptr any) {
	t.Helper()
	f := &filler{t: t}
	f.value(reflect.ValueOf(ptr).Elem(), "v", 0)
}

func isID(t reflect.Type) bool {
	if !reflect.PointerTo(t).Implements(textType) {
		return false
	}
	if t.Kind() == reflect.Array {
		return t.Len() == 16
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := range t.NumField() {
		if t.Field(i).IsExported() {
			return false
		}
	}
	return true
}

func (f *filler) value(v reflect.Value, name string, depth int) {
	f.t.Helper()
	if depth > maxDepth {
		return
	}
	switch {
	case v.Type() == timeType:
		f.n++
		v.Set(reflect.ValueOf(time.Date(2027, 1, 2, 3, 4, f.n%60, 123456000, time.UTC)))
		return
	case v.Type() == rawType:
		v.SetBytes([]byte(`{"k":1}`))
		return
	case isID(v.Type()):
		f.ids++
		text := fmt.Sprintf("0192a000-0000-7000-8000-%012x", idBase-f.ids)
		u, ok := v.Addr().Interface().(encoding.TextUnmarshaler)
		if !ok {
			f.t.Fatalf("goldentest：%s 的 %s 不能從文字還原", name, v.Type())
		}
		if err := u.UnmarshalText([]byte(text)); err != nil {
			f.t.Fatalf("goldentest：%s：%v", name, err)
		}
		return
	}
	switch v.Kind() { //nolint:exhaustive // other kinds cannot carry a wire value and stay zero
	case reflect.String:
		v.SetString(name)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		f.n++
		v.SetInt(int64(f.n % 100))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Float32, reflect.Float64:
		f.n++
		v.SetFloat(float64(f.n%100) + 0.5)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		f.value(v.Elem(), name, depth+1)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := range v.Len() {
			f.value(v.Index(i), name, depth+1)
		}
	case reflect.Array:
		for i := range v.Len() {
			f.value(v.Index(i), name, depth+1)
		}
	case reflect.Map:
		key, elem := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		f.value(key, name, depth+1)
		f.value(elem, name, depth+1)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, elem)
	case reflect.Struct:
		for i := range v.NumField() {
			if field := v.Type().Field(i); field.IsExported() {
				f.value(v.Field(i), field.Name, depth+1)
			}
		}
	}
}

type Wire struct {
	Filled json.RawMessage `json:"filled"`
	Zero   json.RawMessage `json:"zero"`
}

func Types(t testing.TB, file string, values ...any) {
	t.Helper()
	got, types := map[string]Wire{}, map[string]reflect.Type{}
	for _, value := range values {
		typ := reflect.TypeOf(value)
		filled := reflect.New(typ)
		Fill(t, filled.Interface())
		if seen, ok := types[typ.Name()]; ok && seen != typ {
			t.Fatalf("goldentest：%s 與 %s 同名", seen, typ)
		}
		types[typ.Name()] = typ
		got[typ.Name()] = Wire{Filled: marshal(t, filled.Interface()), Zero: marshal(t, reflect.New(typ).Interface())}
	}
	Check(t, file, got)
}

func Call(t testing.TB, fn any) []any {
	t.Helper()
	v := reflect.ValueOf(fn)
	f := &filler{t: t}
	args := make([]reflect.Value, v.Type().NumIn())
	for i := range args {
		arg := reflect.New(v.Type().In(i)).Elem()
		f.value(arg, "v", 0)
		args[i] = arg
	}
	var out []any
	for _, r := range v.Call(args) {
		if err, ok := r.Interface().(error); ok {
			t.Fatalf("goldentest：%v", err)
		}
		if r.Type() == reflect.TypeFor[error]() {
			continue
		}
		out = append(out, Hex(r.Interface()))
	}
	return out
}

func Hex(value any) any {
	v := reflect.ValueOf(value)
	if k := v.Kind(); (k != reflect.Slice && k != reflect.Array) || v.Type().Elem().Kind() != reflect.Uint8 {
		return value
	}
	if _, ok := value.(encoding.TextMarshaler); ok {
		return value
	}
	b := make([]byte, v.Len())
	reflect.Copy(reflect.ValueOf(b), v)
	return hex.EncodeToString(b)
}

func marshal(t testing.TB, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		b, err = json.Marshal(plain(t, reflect.ValueOf(v)))
	}
	if err != nil {
		t.Fatalf("goldentest：%T：%v", v, err)
	}
	return b
}

func plain(t testing.TB, v reflect.Value) any {
	t.Helper()
	if _, ok := v.Interface().(json.Marshaler); ok {
		return v.Interface()
	}
	if _, ok := v.Interface().(encoding.TextMarshaler); ok {
		return v.Interface()
	}
	switch v.Kind() { //nolint:exhaustive // every other kind is already JSON-encodable as it is
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		return plain(t, v.Elem())
	case reflect.Struct:
		out := map[string]any{}
		for i := range v.NumField() {
			if field := v.Type().Field(i); field.IsExported() {
				out[field.Name] = plain(t, v.Field(i))
			}
		}
		return out
	case reflect.Map:
		var pairs []string
		for _, key := range v.MapKeys() {
			pair, err := json.Marshal([]any{plain(t, key), plain(t, v.MapIndex(key))})
			if err != nil {
				t.Fatalf("goldentest：%s：%v", v.Type(), err)
			}
			pairs = append(pairs, string(pair))
		}
		slices.Sort(pairs)
		out := []json.RawMessage{}
		for _, pair := range pairs {
			out = append(out, json.RawMessage(pair))
		}
		return out
	case reflect.Slice, reflect.Array:
		out := []any{}
		for i := range v.Len() {
			out = append(out, plain(t, v.Index(i)))
		}
		return out
	default:
		return v.Interface()
	}
}

func Check(t testing.TB, file string, got any) {
	t.Helper()
	b, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	path := filepath.Join("testdata", file)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // the golden file name is chosen by the calling test
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(b) {
		t.Errorf("%s 與現在的輸出不同（刻意改線格式時 UPDATE_GOLDEN=1 重寫）：\n%s", path, b)
	}
}
