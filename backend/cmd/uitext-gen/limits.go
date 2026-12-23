package main

import (
	"fmt"
	"go/format"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const limitsOption protoreflect.FullName = "hawkr.common.v1alpha1.limits"

var limitsGoTargets = map[string]struct{ Dir, Package string }{
	"cart": {"backend/internal/modules/cart/internal/model", "model"},

	"catalog": {"backend/internal/modules/catalog/internal/model", "model"},

	"coupon": {"backend/internal/modules/coupon/internal/model", "model"},

	"admin.catalog": {"backend/internal/modules/catalog/internal/model", "model"},

	"ordering": {"backend/internal/modules/ordering/internal/model", "model"},

	"admin.ordering": {"backend/internal/httpapi/ordering", "ordering"},

	"payment": {"backend/internal/modules/payment/internal/model", "model"},

	"admin.identity": {"backend/internal/httpapi/identity", "identity"},

	"admin.seller": {"backend/internal/httpapi/seller", "seller"},
}

const (
	limitItems = "items"

	limitRunes = "runes"

	limitTotalRunes = "total_runes"

	limitImageItems = "image_items"
)

var limitKinds = []struct{ Kind, Field, GoSuffix string }{
	{limitItems, "max_items", ""},
	{limitRunes, "max_runes", "Runes"},
	{limitTotalRunes, "max_total_runes", "TotalRunes"},
	{limitImageItems, "max_image_items", "ImageItems"},
}

type LimitField struct {
	Message string

	Name string

	Kind string

	Count int64
}

func (l *LimitField) Value() int64 { return l.Count }

func (l *LimitField) Path() string { return l.Message + "." + l.Name }

func (l *LimitField) unit() string { return l.Kind }

func (l *LimitField) pkg() string {
	best := ""
	for k := range limitsGoTargets {
		if strings.HasPrefix(l.Message, k+".") && len(k) > len(best) {
			best = k
		}
	}
	if best == "" {
		return strings.SplitN(l.Message, ".", 2)[0]
	}
	return best
}

func (l *LimitField) goSuffix() string {
	for _, k := range limitKinds {
		if k.Kind == l.Kind {
			return k.GoSuffix
		}
	}
	return ""
}

func (l *LimitField) goName() string {
	suffix := l.goSuffix()
	msg := strings.TrimPrefix(l.Message, l.pkg()+".")
	return "Max" + pascal(msg) + pascal(l.Name) + suffix
}

func (s *Schema) LimitFields() ([]*LimitField, error) {
	d, err := s.files.FindDescriptorByName(limitsOption)
	if err != nil {
		return nil, fmt.Errorf("image 沒有 %s 的定義：生成的常數會是空的", limitsOption)
	}
	xd, ok := d.(protoreflect.ExtensionDescriptor)
	if !ok || xd.IsList() || xd.Message() == nil || xd.Message().FullName() != "hawkr.common.v1alpha1.Limits" {
		return nil, fmt.Errorf("%s 必須是單值 Limits 的 FieldOptions 擴充欄位", limitsOption)
	}
	kindFields := map[string]protoreflect.FieldDescriptor{}
	for _, k := range limitKinds {
		fd := xd.Message().Fields().ByName(protoreflect.Name(k.Field))
		if fd == nil {
			return nil, fmt.Errorf("limits 的訊息 Limits 必須有 %s", k.Field)
		}
		kindFields[k.Kind] = fd
	}
	xt := dynamicpb.NewExtensionType(xd)
	resolver := &protoregistry.Types{}
	if err := resolver.RegisterExtension(xt); err != nil {
		return nil, err
	}
	var out []*LimitField
	var errs errList
	var walk func(fd protoreflect.FileDescriptor, ms protoreflect.MessageDescriptors, known bool)
	walk = func(fd protoreflect.FileDescriptor, ms protoreflect.MessageDescriptors, known bool) {
		for i := range ms.Len() {
			m := ms.Get(i)
			fs := m.Fields()
			for j := range fs.Len() {
				f := fs.Get(j)
				raw, ok := f.Options().(*descriptorpb.FieldOptions)
				if !ok || raw == nil {
					continue
				}
				b, err := proto.Marshal(raw)
				if err != nil {
					errs.addf("%s：%v", f.FullName(), err)
					continue
				}
				var opts descriptorpb.FieldOptions
				if err := (proto.UnmarshalOptions{Resolver: resolver}).Unmarshal(b, &opts); err != nil {
					errs.addf("%s：%v", f.FullName(), err)
					continue
				}
				if !opts.ProtoReflect().Has(xt.TypeDescriptor()) {
					continue
				}
				if !known {
					errs.addf("%s：欄位掛了 %s，但 package %s 不在生成器認得的範圍", f.FullName(), limitsOption, fd.Package())
					continue
				}
				v := opts.ProtoReflect().Get(xt.TypeDescriptor()).Message()
				out = append(out, s.limitFields(f, v, kindFields, &errs)...)
			}
			walk(fd, m.Messages(), known)
		}
	}
	s.files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		_, known := s.pkgShort[string(fd.Package())]
		walk(fd, fd.Messages(), known)
		return true
	})
	if err := errs.err(); err != nil {
		return nil, err
	}
	if err := checkLimitTargets(out); err != nil {
		return nil, err
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Message < out[j].Message })
	return out, nil
}

func (s *Schema) limitFields(f protoreflect.FieldDescriptor, v protoreflect.Message, kindFields map[string]protoreflect.FieldDescriptor, errs *errList) []*LimitField {
	pkg := string(f.ParentFile().Package())
	msg := s.pkgShort[pkg] + "." + strings.TrimPrefix(string(f.Parent().FullName()), pkg+".")
	var out []*LimitField
	ok := true
	for _, k := range limitKinds {
		n := v.Get(kindFields[k.Kind]).Int()
		if n == 0 {
			continue
		}
		var fits bool
		switch k.Kind {
		case limitItems:
			fits = f.IsList()
		case limitRunes:
			fits = f.Kind() == protoreflect.StringKind
		default:
			fits = f.IsList() && f.Kind() == protoreflect.MessageKind
		}
		switch {
		case n < 0:
			errs.addf("%s：%s 的 %s 不得為負", f.FullName(), limitsOption, k.Field)
			ok = false
		case !fits:
			errs.addf("%s：%s 不能掛在這種欄位（max_items 要 repeated；max_runes 要 string 或 repeated string；max_total_runes、max_image_items 要 repeated 訊息）", f.FullName(), k.Field)
			ok = false
		default:
			out = append(out, &LimitField{Message: msg, Name: string(f.Name()), Kind: k.Kind, Count: n})
		}
	}
	if len(out) == 0 && ok {
		errs.addf("%s：%s 必須至少設一種上限（大於 0）", f.FullName(), limitsOption)
	}
	if !ok {
		return nil
	}
	return out
}

func EmitGoLimits(fields []*LimitField) (map[string][]byte, error) {
	byDir := map[string][]*LimitField{}
	for _, l := range fields {
		byDir[limitsGoTargets[l.pkg()].Dir] = append(byDir[limitsGoTargets[l.pkg()].Dir], l)
	}
	out := map[string][]byte{}
	for dir, fs := range byDir {
		var b strings.Builder
		fmt.Fprintf(&b, "// Code generated by backend/cmd/uitext-gen; DO NOT EDIT.\n// %s\n\npackage %s\n\nconst (\n", generatedHeader, limitsGoTargets[fs[0].pkg()].Package)
		for _, l := range fs {
			fmt.Fprintf(&b, "\t%s = %d\n", l.goName(), l.Value())
		}
		b.WriteString(")\n")
		src, err := format.Source([]byte(b.String()))
		if err != nil {
			return nil, err
		}
		out[dir+"/limits_gen.go"] = src
	}
	return out, nil
}

func EmitTSLimits(fields []*LimitField) []byte {
	var b strings.Builder
	b.WriteString(tsHeader)
	for _, l := range fields {
		fmt.Fprintf(&b, "\nexport const %s = %d;\n", limitConstName(l), l.Value())
	}
	return []byte(b.String())
}

func limitConstName(l *LimitField) string {
	return constName(l.Path()) + "_MAX_" + strings.ToUpper(l.unit())
}

func checkLimitTargets(fields []*LimitField) error {
	var errs errList
	seen := map[string]bool{}
	for _, l := range fields {
		target, ok := limitsGoTargets[l.pkg()]
		if !ok {
			errs.addf("%s：package %s 沒有登記 Go 常數的輸出位置（limitsGoTargets）", l.Path(), l.pkg())
			continue
		}
		key := target.Dir + "/" + l.goName()
		if seen[key] {
			errs.addf("%s：生成的常數名 %s 重複", l.Path(), l.goName())
		}
		seen[key] = true
	}
	return errs.err()
}
