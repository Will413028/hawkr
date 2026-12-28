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
	applicableSubjectKindsOption protoreflect.FullName = "hawkr.common.v1alpha1.applicable_subject_kinds"
	policyCategoryEnum           protoreflect.FullName = "hawkr.common.v1alpha1.PolicyCategory"
	subjectKindEnum              protoreflect.FullName = "hawkr.common.v1alpha1.SubjectKind"
)

type policyApplicability struct {
	policyEnum     *EnumInfo
	subjectEnum    *EnumInfo
	byKind         map[protoreflect.Name][]protoreflect.EnumValueDescriptor
	governance     []protoreflect.EnumValueDescriptor
	community      []protoreflect.EnumValueDescriptor
	communityKinds []protoreflect.EnumValueDescriptor
}

func (s *Schema) policyApplicability() (*policyApplicability, error) {
	policyEnum, ok := s.enumByName(string(policyCategoryEnum))
	if !ok {
		return nil, fmt.Errorf("image 沒有 %s", policyCategoryEnum)
	}
	subjectEnum, ok := s.enumByName(string(subjectKindEnum))
	if !ok {
		return nil, fmt.Errorf("image 沒有 %s", subjectKindEnum)
	}
	kindDescriptor, err := s.files.FindDescriptorByName(applicableSubjectKindsOption)
	if err != nil {
		return nil, fmt.Errorf("image 沒有 %s 的定義", applicableSubjectKindsOption)
	}
	kindExtension, ok := kindDescriptor.(protoreflect.ExtensionDescriptor)
	if !ok || !kindExtension.IsList() || kindExtension.Kind() != protoreflect.StringKind || kindExtension.ContainingMessage().FullName() != "google.protobuf.EnumValueOptions" {
		return nil, fmt.Errorf("%s 必須是 repeated string 的 EnumValueOptions 擴充欄位", applicableSubjectKindsOption)
	}
	resolver := &protoregistry.Types{}
	kindType := dynamicpb.NewExtensionType(kindExtension)
	if err := resolver.RegisterExtension(kindType); err != nil {
		return nil, err
	}
	result := &policyApplicability{
		policyEnum:  policyEnum,
		subjectEnum: subjectEnum,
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
		result.governance = append(result.governance, category)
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
			kind := subjectEnum.Desc.Values().ByName(name)
			switch {
			case kind == nil:
				errs.addf("%s：%s 不存在於 %s", category.FullName(), name, subjectKindEnum)
			case kind.Number() == 0:
				errs.addf("%s：%s 不得是 UNSPECIFIED", category.FullName(), name)
			case rows[category.Name()][name]:
				errs.addf("%s：%s 重複列出 %s", category.FullName(), applicableSubjectKindsOption, name)
			default:
				rows[category.Name()][name] = true
				result.byKind[name] = append(result.byKind[name], category)
			}
		}
		if len(rows[category.Name()]) == 0 && category.Name() != protoreflect.Name(policyEnum.Prefix+"OTHER") {
			errs.addf("%s：只有 OTHER 可以不適用於對象種類", category.FullName())
		}
	}
	if err := errs.err(); err != nil {
		return nil, err
	}
	other := policyEnum.Desc.Values().ByName(protoreflect.Name(policyEnum.Prefix + "OTHER"))
	if other == nil || len(rows[other.Name()]) != 0 {
		return nil, fmt.Errorf("OTHER 必須不適用於任何對象種類")
	}
	product := subjectEnum.Desc.Values().ByName(protoreflect.Name(subjectEnum.Prefix + "PRODUCT"))
	if product == nil || product.Number() == 0 {
		return nil, fmt.Errorf("%s 沒有 PRODUCT", subjectKindEnum)
	}
	for i := range subjectEnum.Desc.Values().Len() {
		kind := subjectEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		categories := categoriesForKind(policyEnum.Desc, rows, kind.Name())
		if len(categories) == 0 {
			return nil, fmt.Errorf("%s：沒有政策類別適用於 %s", subjectKindEnum, kind.Name())
		}
		if kind.Name() == protoreflect.Name(subjectEnum.Prefix+"STORE") {
			continue
		}
		if kind.Number() != product.Number() {
			result.communityKinds = append(result.communityKinds, kind)
		}
	}
	if len(result.communityKinds) == 0 {
		return nil, fmt.Errorf("%s：沒有社群對象種類", subjectKindEnum)
	}
	result.community = categoriesForKind(policyEnum.Desc, rows, result.communityKinds[0].Name())
	for _, kind := range result.communityKinds[1:] {
		categories := categoriesForKind(policyEnum.Desc, rows, kind.Name())
		if !sameEnumValues(result.community, categories) {
			return nil, fmt.Errorf("%s：PRODUCT 與 STORE 以外的適用類別必須一致", subjectKindEnum)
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

func emitGoPolicyApplicability(a *policyApplicability) ([]byte, error) {
	var b strings.Builder
	b.WriteString("// Code generated by backend/cmd/uitext-gen; DO NOT EDIT.\n// " + generatedHeader + "\n\npackage policy\n\nimport \"github.com/Will413028/hawkr/backend/internal/platform/contentkind\"\n")
	b.WriteString("\nvar applicableCategoriesByKind = map[contentkind.Kind][]Category{\n")
	for i := range a.subjectEnum.Desc.Values().Len() {
		kind := a.subjectEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		fmt.Fprintf(&b, "\tcontentkind.Kind(%q): {", strings.TrimPrefix(string(kind.Name()), a.subjectEnum.Prefix))
		for _, category := range a.byKind[kind.Name()] {
			fmt.Fprintf(&b, "Category(%q),", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
		}
		b.WriteString("},\n")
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
	fmt.Fprintf(&b, "import { SubjectKind } from %s;\n", jsString(tsModule(a.subjectEnum)))
	b.WriteString("\nexport const communityAssessableCategories: readonly PolicyCategory[] = [\n")
	for _, category := range a.community {
		fmt.Fprintf(&b, "\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("];\n\nexport const allStoreGovernanceCategories: readonly PolicyCategory[] = [\n")
	for _, category := range a.governance {
		fmt.Fprintf(&b, "\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
	}
	b.WriteString("];\n\nconst categoriesBySubjectKind: ReadonlyMap<SubjectKind, readonly PolicyCategory[]> = new Map([\n")
	for i := range a.subjectEnum.Desc.Values().Len() {
		kind := a.subjectEnum.Desc.Values().Get(i)
		if kind.Number() == 0 {
			continue
		}
		fmt.Fprintf(&b, "\t[SubjectKind.%s, [\n", strings.TrimPrefix(string(kind.Name()), a.subjectEnum.Prefix))
		for _, category := range a.byKind[kind.Name()] {
			fmt.Fprintf(&b, "\t\tPolicyCategory.%s,\n", strings.TrimPrefix(string(category.Name()), a.policyEnum.Prefix))
		}
		b.WriteString("\t]],\n")
	}
	b.WriteString("]);\n\nexport function assessableFor(kind: SubjectKind): readonly PolicyCategory[] {\n\treturn categoriesBySubjectKind.get(kind) ?? [];\n}\n")
	fmt.Fprintf(&b, "\nexport function reporterSelectableFor(\n\tkind: SubjectKind,\n): readonly PolicyCategory[] {\n\tconst applicable = assessableFor(kind);\n\tif (applicable.length === 0) return [];\n\treturn [\n\t\t...applicable.filter((c) => c !== PolicyCategory.%s),\n\t\tPolicyCategory.%s,\n\t];\n}\n", "PLATFORM_ABUSE", "OTHER")
	return []byte(b.String())
}
