package main

import (
	"fmt"
	"go/format"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const (
	applicableContentKindsOption protoreflect.FullName = "hawkr.common.v1alpha1.applicable_content_kinds"
	storeAssessableOption        protoreflect.FullName = "hawkr.common.v1alpha1.store_assessable"
	policyCategoryEnum           protoreflect.FullName = "hawkr.common.v1alpha1.PolicyCategory"
	contentKindEnum              protoreflect.FullName = "hawkr.seller.v1alpha1.ContentKind"
)

type policyApplicability struct {
	policyEnum     *EnumInfo
	contentEnum    *EnumInfo
	byKind         map[protoreflect.Name][]protoreflect.EnumValueDescriptor
	store          []protoreflect.EnumValueDescriptor
	governance     []protoreflect.EnumValueDescriptor
	community      []protoreflect.EnumValueDescriptor
	communityKinds []protoreflect.EnumValueDescriptor
}

func (s *Schema) policyApplicability() (*policyApplicability, error) {
	policyEnum, ok := s.enumByName(string(policyCategoryEnum))
	if !ok {
		return nil, fmt.Errorf("image 沒有 %s", policyCategoryEnum)
	}
	contentEnum, ok := s.enumByName(string(contentKindEnum))
	if !ok {
		return nil, fmt.Errorf("image 沒有 %s", contentKindEnum)
	}
	kindDescriptor, err := s.files.FindDescriptorByName(applicableContentKindsOption)
	if err != nil {
		return nil, fmt.Errorf("image 沒有 %s 的定義", applicableContentKindsOption)
	}
	kindExtension, ok := kindDescriptor.(protoreflect.ExtensionDescriptor)
	if !ok || !kindExtension.IsList() || kindExtension.Kind() != protoreflect.StringKind || kindExtension.ContainingMessage().FullName() != "google.protobuf.EnumValueOptions" {
		return nil, fmt.Errorf("%s 必須是 repeated string 的 EnumValueOptions 擴充欄位", applicableContentKindsOption)
	}
	storeDescriptor, err := s.files.FindDescriptorByName(storeAssessableOption)
	if err != nil {
		return nil, fmt.Errorf("image 沒有 %s 的定義", storeAssessableOption)
	}
	storeExtension, ok := storeDescriptor.(protoreflect.ExtensionDescriptor)
	if !ok || storeExtension.IsList() || storeExtension.Kind() != protoreflect.BoolKind || storeExtension.ContainingMessage().FullName() != "google.protobuf.EnumValueOptions" {
		return nil, fmt.Errorf("%s 必須是 bool 的 EnumValueOptions 擴充欄位", storeAssessableOption)
	}
	resolver := &protoregistry.Types{}
	kindType := dynamicpb.NewExtensionType(kindExtension)
	if err := resolver.RegisterExtension(kindType); err != nil {
		return nil, err
	}
	storeType := dynamicpb.NewExtensionType(storeExtension)
	if err := resolver.RegisterExtension(storeType); err != nil {
		return nil, err
	}
	result := &policyApplicability{
		policyEnum:  policyEnum,
		contentEnum: contentEnum,
		byKind:      map[protoreflect.Name][]protoreflect.EnumValueDescriptor{},
	}
	rows := map[protoreflect.Name]map[protoreflect.Name]bool{}
	var errs errList
	for i := range policyEnum.Desc.Values().Len() {
		category := policyEnum.Desc.Values().Get(i)
		if category.Number() == 0 {
			continue
		}
		raw, ok := category.Options().(*descriptorpb.EnumValueOptions)
		if !ok || raw == nil {
			if category.Name() != protoreflect.Name(policyEnum.Prefix+"OTHER") {
				errs.addf("%s：缺 enum value options", category.FullName())
				continue
			}
			raw = &descriptorpb.EnumValueOptions{}
		}
		data, err := proto.Marshal(raw)
		if err != nil {
			errs.addf("%s：%v", category.FullName(), err)
			continue
		}
		var options descriptorpb.EnumValueOptions
		if err := (proto.UnmarshalOptions{Resolver: resolver}).Unmarshal(data, &options); err != nil {
			errs.addf("%s：%v", category.FullName(), err)
			continue
		}
		reflectOptions := options.ProtoReflect()
		isOther := category.Name() == protoreflect.Name(policyEnum.Prefix+"OTHER")
		if !reflectOptions.Has(storeType.TypeDescriptor()) && !isOther {
			errs.addf("%s：缺 %s", category.FullName(), storeAssessableOption)
			continue
		}
		storeAssessable := reflectOptions.Has(storeType.TypeDescriptor()) && reflectOptions.Get(storeType.TypeDescriptor()).Bool()
		if storeAssessable {
			result.store = append(result.store, category)
		}
		if storeAssessable || isOther {
			result.governance = append(result.governance, category)
		}
		var list protoreflect.List
		if reflectOptions.Has(kindType.TypeDescriptor()) {
			list = reflectOptions.Get(kindType.TypeDescriptor()).List()
		}
		rows[category.Name()] = map[protoreflect.Name]bool{}
		kindCount := 0
		if list != nil {
			kindCount = list.Len()
		}
		for j := range kindCount {
			name := protoreflect.Name(list.Get(j).String())
			kind := contentEnum.Desc.Values().ByName(name)
			switch {
			case kind == nil:
				errs.addf("%s：%s 不存在於 %s", category.FullName(), name, contentKindEnum)
			case kind.Number() == 0:
				errs.addf("%s：%s 不得是 UNSPECIFIED", category.FullName(), name)
			case rows[category.Name()][name]:
				errs.addf("%s：%s 重複列出 %s", category.FullName(), applicableContentKindsOption, name)
			default:
				rows[category.Name()][name] = true
				result.byKind[name] = append(result.byKind[name], category)
			}
		}
		if len(rows[category.Name()]) == 0 && category.Name() != protoreflect.Name(policyEnum.Prefix+"OTHER") {
			errs.addf("%s：只有 OTHER 可以不適用於內容種類", category.FullName())
		}
	}
	if err := errs.err(); err != nil {
		return nil, err
	}
	other := policyEnum.Desc.Values().ByName(protoreflect.Name(policyEnum.Prefix + "OTHER"))
	if other == nil || len(rows[other.Name()]) != 0 || containsEnumValue(result.store, other) {
		return nil, fmt.Errorf("OTHER 必須不適用於任何內容種類，也不能列入 store assessable")
	}
	product := contentEnum.Desc.Values().ByName(protoreflect.Name(contentEnum.Prefix + "PRODUCT"))
	if product == nil || product.Number() == 0 {
		return nil, fmt.Errorf("%s 沒有 PRODUCT", contentKindEnum)
	}
	for i := range contentEnum.Desc.Values().Len() {
		kind := contentEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		categories := categoriesForKind(policyEnum.Desc, rows, kind.Name())
		if len(categories) == 0 {
			return nil, fmt.Errorf("%s：沒有政策類別適用於 %s", contentKindEnum, kind.Name())
		}
		if kind.Number() != product.Number() {
			result.communityKinds = append(result.communityKinds, kind)
		}
	}
	if len(result.communityKinds) == 0 {
		return nil, fmt.Errorf("%s：沒有社群內容種類", contentKindEnum)
	}
	result.community = categoriesForKind(policyEnum.Desc, rows, result.communityKinds[0].Name())
	for _, kind := range result.communityKinds[1:] {
		categories := categoriesForKind(policyEnum.Desc, rows, kind.Name())
		if !sameEnumValues(result.community, categories) {
			return nil, fmt.Errorf("%s：非 PRODUCT 的適用類別必須一致", contentKindEnum)
		}
	}
	return result, nil
}

func categoriesForKind(policy protoreflect.EnumDescriptor, rows map[protoreflect.Name]map[protoreflect.Name]bool, kind protoreflect.Name) []protoreflect.EnumValueDescriptor {
	var out []protoreflect.EnumValueDescriptor
	for i := range policy.Values().Len() {
		category := policy.Values().Get(i)
		if rows[category.Name()][kind] {
			out = append(out, category)
		}
	}
	return out
}

func sameEnumValues(a, b []protoreflect.EnumValueDescriptor) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Number() != b[i].Number() {
			return false
		}
	}
	return true
}

func containsEnumValue(values []protoreflect.EnumValueDescriptor, want protoreflect.EnumValueDescriptor) bool {
	for _, value := range values {
		if value.Number() == want.Number() {
			return true
		}
	}
	return false
}

func emitGoPolicyApplicability(a *policyApplicability) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated by backend/cmd/uitext-gen; DO NOT EDIT.\n// " + generatedHeader + "\n\npackage policy\n\nimport \"github.com/Will413028/hawkr/backend/internal/platform/contentkind\"\n")
	b.WriteString("\nvar applicableCategoriesByKind = map[contentkind.Kind][]Category{\n")
	for i := range a.contentEnum.Desc.Values().Len() {
		kind := a.contentEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		fmt.Fprintf(&b, "\tcontentkind.Kind(%q): {", strings.TrimPrefix(string(kind.Name()), a.contentEnum.Prefix))
		for _, category := range a.byKind[kind.Name()] {
			fmt.Fprintf(&b, "Category(%q),", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\nvar storeAssessableCategoriesGenerated = []Category{\n")
	for _, category := range a.store {
		fmt.Fprintf(&b, "\tCategory(%q),\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("}\n\nvar communityAssessableCategoriesGenerated = []Category{\n")
	for _, category := range a.community {
		fmt.Fprintf(&b, "\tCategory(%q),\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("}\n")
	return format.Source([]byte(b.String()))
}

func emitTSPolicyApplicability(a *policyApplicability) []byte {
	var b strings.Builder
	b.WriteString(tsHeader)
	fmt.Fprintf(&b, "import { PolicyCategory } from %s;\n", jsString(tsModule(a.policyEnum)))
	fmt.Fprintf(&b, "import { ContentKind } from %s;\n", jsString(tsModule(a.contentEnum)))
	b.WriteString("\nexport const storeAssessableCategories: readonly PolicyCategory[] = [\n")
	for _, category := range a.store {
		fmt.Fprintf(&b, "\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("];\n\nexport const communityAssessableCategories: readonly PolicyCategory[] = [\n")
	for _, category := range a.community {
		fmt.Fprintf(&b, "\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("];\n\nexport const allStoreGovernanceCategories: readonly PolicyCategory[] = [\n")
	for _, category := range a.governance {
		fmt.Fprintf(&b, "\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("];\n\nconst categoriesByContentKind: ReadonlyMap<ContentKind, readonly PolicyCategory[]> = new Map([\n")
	for i := range a.contentEnum.Desc.Values().Len() {
		kind := a.contentEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		fmt.Fprintf(&b, "\t[ContentKind.%s, [\n", strings.TrimPrefix(string(kind.Name()), a.contentEnum.Prefix))
		for _, category := range a.byKind[kind.Name()] {
			fmt.Fprintf(&b, "\t\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
		}
		b.WriteString("\t]],\n")
	}
	b.WriteString("]);\n\nexport function assessableFor(kind: ContentKind): readonly PolicyCategory[] {\n\treturn categoriesByContentKind.get(kind) ?? [];\n}\n")
	return []byte(b.String())
}

func emitDartPolicyApplicability(a *policyApplicability) []byte {
	var b strings.Builder
	b.WriteString("// dart format off\n// 由 backend/cmd/uitext-gen 生成，不得手改；重新生成：在 backend 目錄執行 make uitext。\n\n// ignore_for_file: unused_import, prefer_single_quotes\n")
	fmt.Fprintf(&b, "\nimport '%s' as %s;\n", dartLibrary(a.policyEnum), dartAlias(a.policyEnum))
	fmt.Fprintf(&b, "import '%s' as %s;\n", dartLibrary(a.contentEnum), dartAlias(a.contentEnum))
	g := &dartGen{}
	policyType := g.typeName(a.policyEnum)
	kindType := g.typeName(a.contentEnum)
	b.WriteString("\nconst List<" + policyType + "> storeAssessableCategories = <" + policyType + ">[\n")
	for _, category := range a.store {
		fmt.Fprintf(&b, "  %s.%s,\n", policyType, category.Name())
	}
	b.WriteString("];\n\nconst List<" + policyType + "> communityAssessableCategories = <" + policyType + ">[\n")
	for _, category := range a.community {
		fmt.Fprintf(&b, "  %s.%s,\n", policyType, category.Name())
	}
	b.WriteString("];\n\nconst List<" + policyType + "> allStoreGovernanceCategories = <" + policyType + ">[\n")
	for _, category := range a.governance {
		fmt.Fprintf(&b, "  %s.%s,\n", policyType, category.Name())
	}
	b.WriteString("];\n\nconst Map<" + kindType + ", List<" + policyType + ">> _categoriesByContentKind = <" + kindType + ", List<" + policyType + ">>{\n")
	for i := range a.contentEnum.Desc.Values().Len() {
		kind := a.contentEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		fmt.Fprintf(&b, "  %s.%s: <%s>[\n", kindType, kind.Name(), policyType)
		for _, category := range a.byKind[kind.Name()] {
			fmt.Fprintf(&b, "    %s.%s,\n", policyType, category.Name())
		}
		b.WriteString("  ],\n")
	}
	b.WriteString("};\n\nList<" + policyType + "> assessableFor(" + kindType + " kind) =>\n    _categoriesByContentKind[kind] ?? const <" + policyType + ">[];\n")
	return []byte(b.String())
}
