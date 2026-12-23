package main

import (
	"fmt"
	"slices"
	"strings"
)

func (m *Model) EmitSwiftGoldenCalls() []byte {
	funcs := m.swiftFuncs()
	enums := map[string]*EnumInfo{}
	for _, f := range funcs {
		if f.Enum != nil {
			enums[swiftTypeName(f.Enum)] = f.Enum
		}
		for _, p := range f.Params {
			if p.Enum != nil {
				enums[swiftTypeName(p.Enum)] = p.Enum
			}
		}
	}
	var numbers []string
	for _, e := range enums {
		for _, v := range enumNames(e) {
			numbers = append(numbers, fmt.Sprintf("%s: %d,\n", swiftString(enumValueKey(e, string(v.Name()))), v.Number()))
		}
	}
	slices.Sort(numbers)

	var b strings.Builder
	b.WriteString(swiftHeader)
	b.WriteString("\nimport Connect\nimport HawkrAPI\nimport HawkrUIText\n\nprivate let enumNumbers: [String: Int] = [\n")
	b.WriteString(strings.Join(numbers, ""))
	b.WriteString("]\n\nprivate let codes: [String: Code] = [\n")
	for _, c := range connectCodes {
		fmt.Fprintf(&b, "%s: .%s,\n", swiftString(c), swiftCodeCase(c))
	}
	b.WriteString("]\n\n")
	b.WriteString(`private func number(_ enumName: String, _ value: String) throws -> Int {
guard let found = enumNumbers["\(enumName).\(value)"] else {
throw GoldenError.unknown("\(enumName).\(value)")
}
return found
}

private func code(_ value: String) throws -> Code {
guard let found = codes[value] else {
throw GoldenError.unknown(value)
}
return found
}

func goldenText(_ golden: GoldenCase, _ locale: UiLocale) throws -> String? {
switch golden.fn {
`)
	enumValue := func(e *EnumInfo, value string) string {
		return fmt.Sprintf("%s(rawValue: try number(%s, %s))!", swiftTypeName(e), swiftString(string(e.Desc.FullName())), value)
	}
	for _, f := range funcs {
		args := []string{"locale"}
		for _, p := range f.Params {
			var value string
			switch p.Kind { //nolint:exhaustive // 其餘種類走預設分支
			case ParamString:
				value = fmt.Sprintf("try golden.string(%s)", swiftString(p.Name))
			case ParamInteger:
				value = fmt.Sprintf("try golden.integer(%s)", swiftString(p.Name))
			default:
				value = enumValue(p.Enum, fmt.Sprintf("try golden.string(%s)", swiftString(p.Name)))
			}
			args = append(args, p.Name+": "+value)
		}
		joined := strings.Join(args, ", ")
		var call string
		switch f.Kind {
		case FuncNoun:
			call = fmt.Sprintf("%s.uiText(%s)", enumValue(f.Enum, "golden.value ?? \"\""), joined)
		case FuncVariant:
			call = fmt.Sprintf("%s.%s(%s)", enumValue(f.Enum, "golden.value ?? \"\""), lowerFirst(swiftUpperCamel(f.Variant)), joined)
		case FuncSentence, FuncUnknown:
			call = fmt.Sprintf("%s(%s)", lowerFirst(pascal(f.ID)), joined)
		case FuncError:
			call = "commonError(try code(golden.value ?? \"\"), locale)"
		}
		fmt.Fprintf(&b, "case %s:\nreturn %s\n", swiftString(f.ID), call)
	}
	b.WriteString("default:\nthrow GoldenError.unknown(golden.fn)\n}\n}\n")
	return swiftIndent(b.String())
}
