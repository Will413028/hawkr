package main

import (
	"path"
	"sort"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext/icu"
)

type ModuleModel struct {
	Dir  string
	Keys []*ModuleKey

	Files map[string]*File
}

type ModuleKey struct {
	Key    string
	GoName string
	Params []Param
	Msgs   map[string]*Msg

	Staff  bool
	Reason string
}

func (mm *ModuleModel) keyPrefix() string {
	if mm.Dir == httpTextDir {
		return "httpapi"
	}
	return path.Base(path.Dir(path.Dir(mm.Dir)))
}

const reasonKeyPrefix = "reasons."

const reasonDispatchName = "Reason"

func reasonKey(name string) string { return reasonKeyPrefix + name }

func reasonGoName(name string) string { return "Reason" + pascal(strings.ToLower(name)) }

func localeEntries(f *File, loc string) map[string]Entry {
	entries := map[string]Entry{}
	for key, e := range f.Default {
		entries[key] = e
	}
	if loc == staffLocale {
		for key, e := range f.Staff {
			if _, dup := entries[key]; !dup {
				entries[key] = e
			}
		}
	}
	for name, e := range f.Reasons {
		entries[reasonKey(name)] = e
	}
	return entries
}

func buildModule(cfg *Config, mi ModuleInput, reasons *EnumInfo, errs *errList) *ModuleModel {
	mm := &ModuleModel{Dir: mi.Dir, Files: mi.Files}
	src := mi.Files[cfg.SourceLocale]
	if src == nil {
		errs.addf("%s：缺來源語系 %s 的檔", mi.Dir, cfg.SourceLocale)
		return nil
	}
	for loc := range mi.Files {
		if !contains(cfg.Locales, loc) {
			errs.addf("%s：語系 %s 不在 config.json 的 locales", mi.Dir, loc)
		}
	}
	for loc, f := range mi.Files {
		if len(f.Variants) > 0 {
			errs.addf("%s/%s.json：模組句子沒有 variants", mi.Dir, loc)
		}
		if len(f.Reasons) > 0 && mi.Dir != httpTextDir {
			errs.addf("%s/%s.json：reasons 段只在 %s（每個 ErrorReason 的句子都放 HTTP 層的伺服器句子集）", mi.Dir, loc, httpTextDir)
		}
		for name := range f.Reasons {
			if !isReasonMember(reasons, name) {
				errs.addf("%s/%s.json reasons %s：不是 ErrorReason 的非零成員", mi.Dir, loc, name)
			}
		}
		if len(f.Staff) > 0 && loc != staffLocale {
			errs.addf("%s/%s.json：staff 句子只有 %s（ADR D1：staff 受眾的文字只有 zh-TW）", mi.Dir, loc, staffLocale)
		}
	}
	byKey := map[string]*ModuleKey{}
	srcEntries := map[string]Entry{}
	isStaff := map[string]bool{}
	var keys []string
	for key, e := range src.Default {
		keys = append(keys, key)
		srcEntries[key] = e
	}
	for key, e := range src.Staff {
		if cfg.SourceLocale != staffLocale {
			break
		}
		if _, dup := srcEntries[key]; dup {
			errs.addf("%s/%s.json %s：同時在 default 與 staff 段（一句只有一種受眾）", mi.Dir, cfg.SourceLocale, key)
			continue
		}
		keys = append(keys, key)
		srcEntries[key] = e
		isStaff[key] = true
	}
	for name, e := range src.Reasons {
		key := reasonKey(name)
		keys = append(keys, key)
		srcEntries[key] = e
	}
	sort.Strings(keys)
	goNames := map[string]string{reasonDispatchName: "（reason 查表）"}
	for _, key := range keys {
		e := srcEntries[key]
		where := mi.Dir + "/" + cfg.SourceLocale + ".json " + key
		reason, isReason := strings.CutPrefix(key, reasonKeyPrefix)
		isReason = isReason && src.Reasons != nil && hasEntry(src.Reasons, reason)
		okKey := true
		if !isReason {
			for _, seg := range strings.Split(key, ".") {
				if !lowerSnake.MatchString(seg) {
					errs.addf("%s：key 要是 lower_snake 的點分路徑（%q 不合）", where, seg)
					okKey = false
					break
				}
			}
		}
		if !okKey {
			continue
		}
		mk := &ModuleKey{Key: key, GoName: pascal(key), Msgs: map[string]*Msg{}, Staff: isStaff[key]}
		if isReason {
			mk.Reason = reason
			mk.GoName = reasonGoName(reason)
		}
		if prev, dup := goNames[mk.GoName]; dup {
			errs.addf("%s：產生的函式名 %s 與 %s 相同", where, mk.GoName, prev)
			continue
		}
		goNames[mk.GoName] = key
		byKey[key] = mk
		mm.Keys = append(mm.Keys, mk)
		if strings.TrimSpace(e.Description) == "" {
			errs.addf("%s：缺 description", where)
		}
		for name, spec := range e.Params {
			if !paramName.MatchString(name) || reservedParams[name] {
				errs.addf("%s：參數名稱 %q 不合法", where, name)
				continue
			}
			switch {
			case spec.Type == "string" && spec.Enum == "" && spec.Noun == "":
				mk.Params = append(mk.Params, Param{Name: name, Kind: ParamString})
			case spec.Type == "integer" && spec.Enum == "" && spec.Noun == "":
				mk.Params = append(mk.Params, Param{Name: name, Kind: ParamInteger})
			default:
				errs.addf("%s：模組句子的參數只能是 string 或 integer（%s）", where, name)
			}
		}
		sort.Slice(mk.Params, func(i, j int) bool { return mk.Params[i].Name < mk.Params[j].Name })
	}
	for _, loc := range cfg.Locales {
		f := mi.Files[loc]
		if f == nil {
			if contains(cfg.Required, loc) {
				errs.addf("%s：缺 required 語系 %s 的檔", mi.Dir, loc)
			}
			continue
		}
		entries := localeEntries(f, loc)
		for key, e := range entries {
			where := mi.Dir + "/" + loc + ".json " + key
			mk := byKey[key]
			if mk == nil {
				if _, inSrc := srcEntries[key]; !inSrc {
					errs.addf("%s：%s 沒有這個 key（多餘的 key）", where, cfg.SourceLocale)
				}
				continue
			}
			if mk.Staff && loc != cfg.SourceLocale {
				errs.addf("%s：staff 句子只有 %s，不能有 %s 的文字", where, staffLocale, loc)
				continue
			}
			if loc != cfg.SourceLocale && (len(e.Params) > 0 || e.Description != "" || e.Note != "" || e.DescriptionOverride != "") {
				errs.addf("%s：非來源語系只放 message", where)
			}
			ast, err := icu.Parse(e.Message)
			if err != nil {
				errs.addf("%s：訊息不合子集：%v", where, err)
				continue
			}
			mk.Msgs[loc] = &Msg{Text: e.Message, AST: ast}
			checkModuleUses(where, loc, mk, srcEntries[key], ast, errs)
		}
		if contains(cfg.Required, loc) {
			for _, key := range keys {
				if byKey[key] != nil && byKey[key].Staff && loc != cfg.SourceLocale {
					continue
				}
				if entries[key].Message == "" {
					errs.addf("%s/%s.json %s：缺 required 語系的文字", mi.Dir, loc, key)
				}
			}
		}
	}
	return mm
}

func checkModuleUses(where, loc string, mk *ModuleKey, src Entry, ast *icu.Message, errs *errList) {
	uses, conflict := ast.Uses()
	if conflict != "" {
		errs.addf("%s：參數 %s 同時用作不同的型別", where, conflict)
	}
	declared := map[string]Param{}
	for _, p := range mk.Params {
		declared[p.Name] = p
	}
	used := map[string]bool{}
	for _, u := range uses {
		used[u.Name] = true
		p, ok := declared[u.Name]
		if !ok {
			errs.addf("%s：訊息用了沒有宣告的參數 %s", where, u.Name)
			continue
		}
		switch {
		case u.Kind == icu.UseSelect:
			errs.addf("%s：模組句子沒有 enum 參數，不能用 select（%s）", where, u.Name)
		case u.Kind == icu.UsePlural && p.Kind != ParamInteger:
			errs.addf("%s：plural 參數 %s 要是 integer", where, u.Name)
		case u.Kind == icu.UsePlural:
			cats, _ := icu.Categories(loc)
			for _, s := range u.Selectors {
				if !contains(cats, s) {
					errs.addf("%s：參數 %s 的 plural 分支 %q 不屬於 %s", where, u.Name, s, loc)
				}
			}
		}
	}
	for name := range src.Params {
		if !used[name] {
			errs.addf("%s：宣告了參數 %s 但訊息沒有用到（每個語系的參數集合必須與來源相同）", where, name)
		}
	}
}

func hasEntry(m map[string]Entry, k string) bool {
	_, ok := m[k]
	return ok
}

func isReasonMember(reasons *EnumInfo, name string) bool {
	if reasons == nil {
		return false
	}
	for _, v := range reasons.Values {
		if string(v.Name()) == name {
			return true
		}
	}
	return false
}
