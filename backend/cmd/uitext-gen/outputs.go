package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	catalogDir  = "backend/internal/platform/uitext/catalog"
	goDir       = "backend/internal/platform/uitext"
	policyDir   = "backend/internal/platform/policy"
	tsDir       = "packages/hawkr-ui-text-ts"
	apperrDir   = "backend/internal/platform/apperr"
	httpTextDir = "backend/internal/httpapi/internal/text"

	errorReasonEnum = "hawkr.common.v1alpha1.ErrorReason"
)

func (m *Model) Outputs() (map[string][]byte, error) {
	if err := m.checkNames(); err != nil {
		return nil, err
	}
	if err := m.checkEnumValueNames(); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	var err error
	if out[goDir+"/catalog_gen.go"], err = m.EmitGo(); err != nil {
		return nil, fmt.Errorf("catalog_gen.go：%w", err)
	}
	if out[goDir+"/golden_calls_gen_test.go"], err = m.EmitGoGoldenCalls(); err != nil {
		return nil, fmt.Errorf("golden_calls_gen_test.go：%w", err)
	}
	golden, err := m.Golden()
	if err != nil {
		return nil, err
	}
	gb, err := MarshalGolden(golden)
	if err != nil {
		return nil, err
	}
	out[goDir+"/testdata/golden.gen.json"] = gb
	out[tsDir+"/tests/golden.gen.json"] = gb

	for _, loc := range m.Config.Locales {
		b, err := m.EmitMessages(loc)
		if err != nil {
			return nil, err
		}
		out[tsDir+"/src/messages/"+loc+".gen.json"] = b
	}
	out[tsDir+"/src/keys.gen.ts"] = m.EmitTSKeys()
	out[tsDir+"/src/zh-tw.gen.ts"] = m.EmitTSZhTW()
	out[tsDir+"/tests/golden-calls.gen.ts"] = m.EmitTSGoldenCalls()
	if out[tsDir+"/src/enum-manifest.gen.json"], err = m.Manifest(); err != nil {
		return nil, err
	}
	accepted, err := m.Schema.AcceptedFields()
	if err != nil {
		return nil, err
	}
	if out[policyDir+"/accepted_gen.go"], err = EmitGoAccepted(accepted); err != nil {
		return nil, fmt.Errorf("accepted_gen.go：%w", err)
	}
	out[tsDir+"/src/accepted.gen.ts"] = EmitTSAccepted(accepted)
	applicability, err := m.Schema.policyApplicability()
	if err != nil {
		return nil, err
	}
	if out[policyDir+"/applicability_gen.go"], err = emitGoPolicyApplicability(applicability); err != nil {
		return nil, fmt.Errorf("applicability_gen.go：%w", err)
	}
	out[tsDir+"/src/policy-applicability.gen.ts"] = emitTSPolicyApplicability(applicability)
	limits, err := m.Schema.LimitFields()
	if err != nil {
		return nil, err
	}
	goLimits, err := EmitGoLimits(limits)
	if err != nil {
		return nil, fmt.Errorf("limits_gen.go：%w", err)
	}
	for path, b := range goLimits {
		out[path] = b
	}
	out[tsDir+"/src/limits.gen.ts"] = EmitTSLimits(limits)
	if out[apperrDir+"/reasons_gen.go"], err = m.EmitApperrReasons(); err != nil {
		return nil, fmt.Errorf("reasons_gen.go：%w", err)
	}
	if out[swiftSourceDir+"/UiText.gen.swift"], err = m.EmitSwiftText(); err != nil {
		return nil, fmt.Errorf("UiText.gen.swift：%w", err)
	}
	out[swiftSourceDir+"/Accepted.gen.swift"] = m.EmitSwiftAccepted(accepted)
	out[swiftSourceDir+"/Limits.gen.swift"] = m.EmitSwiftLimits(limits)
	out[swiftSourceDir+"/PolicyApplicability.gen.swift"] = emitSwiftPolicyApplicability(applicability)
	out[swiftTestDir+"/GoldenCalls.gen.swift"] = m.EmitSwiftGoldenCalls()
	if out[swiftTestDir+"/golden.gen.json"], err = MarshalGolden(m.swiftGolden(golden)); err != nil {
		return nil, err
	}
	for _, mm := range m.Modules {
		b, err := m.EmitModule(mm)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", mm.Dir, err)
		}
		out["backend/"+strings.TrimPrefix(mm.Dir, "backend/")+"/text_gen.go"] = b
	}
	return out, nil
}

func (m *Model) checkEnumValueNames() error {
	var errs errList
	for _, k := range duplicateEnumKeys(m.usedEnums()) {
		errs.addf("值號表的鍵 %s 重複", k)
	}
	return errs.err()
}

func duplicateEnumKeys(enums []*EnumInfo) []string {
	seen := map[string]bool{}
	var dups []string
	for _, e := range enums {
		for _, v := range enumNames(e) {
			k := enumValueKey(e, string(v.Name()))
			if seen[k] {
				dups = append(dups, k)
			}
			seen[k] = true
		}
	}
	return dups
}

func (m *Model) SourceFiles() (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, loc := range m.Config.Locales {
		b, err := MarshalFile(m.Catalog[loc])
		if err != nil {
			return nil, err
		}
		out[catalogDir+"/"+loc+".json"] = b
	}
	for _, mm := range m.Modules {
		var locs []string
		for loc := range mm.Files {
			locs = append(locs, loc)
		}
		sort.Strings(locs)
		for _, loc := range locs {
			b, err := MarshalFile(mm.Files[loc])
			if err != nil {
				return nil, err
			}
			out[mm.Dir+"/"+loc+".json"] = b
		}
	}
	return out, nil
}
