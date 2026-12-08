package rpc

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

type protoEnum interface {
	~int32
	protoreflect.Enum
}

func EnumFromProto[T ~string, E protoEnum](e E) T {
	d := e.Descriptor()
	v := d.Values().ByNumber(e.Number())
	switch {
	case v == nil:
		return T(strconv.Itoa(int(e.Number())))
	case v.Number() == 0:
		return ""
	}
	return T(strings.TrimPrefix(string(v.Name()), enumPrefix(d)))
}

func EnumToProto[E protoEnum, T ~string](t T) E {
	var zero E
	d := zero.Descriptor()
	v := d.Values().ByName(protoreflect.Name(enumPrefix(d) + string(t)))
	if v == nil {
		return zero
	}
	return E(v.Number())
}

func EnumMismatches[E protoEnum, T ~string](values []T) []string {
	var zero E
	d := zero.Descriptor()
	var out []string
	for _, t := range values {
		e := EnumToProto[E](t)
		if e == zero || EnumFromProto[T](e) != t {
			out = append(out, fmt.Sprintf("模組的 %q 在 %s 沒有對應的值", t, d.FullName()))
		}
	}
	vs := d.Values()
	for i := range vs.Len() {
		v := vs.Get(i)
		if v.Number() == 0 {
			continue
		}
		if !slices.Contains(values, EnumFromProto[T](E(v.Number()))) {
			out = append(out, fmt.Sprintf("%s 的 %s 不是模組的值", d.FullName(), v.Name()))
		}
	}
	return out
}

func enumPrefix(d protoreflect.EnumDescriptor) string {
	return strings.TrimSuffix(string(d.Values().ByNumber(0).Name()), "UNSPECIFIED")
}
