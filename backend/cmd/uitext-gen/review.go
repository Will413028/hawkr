package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func (m *Model) ReasonReviewTable(names []string) ([]byte, error) {
	if m.Reasons == nil {
		return nil, fmt.Errorf("沒有 %s", errorReasonEnum)
	}
	sentences := map[string]map[string]Entry{}
	for _, mm := range m.Modules {
		if mm.Dir != httpTextDir {
			continue
		}
		for loc, f := range mm.Files {
			sentences[loc] = f.Reasons
		}
	}
	modules := m.Schema.methodModules()
	var b strings.Builder
	b.WriteString("| reason | 模組 | 畫面 | client 動作 | zh-TW | en |\n|---|---|---|---|---|---|\n")
	for _, name := range names {
		var val protoreflect.EnumValueDescriptor
		for _, v := range m.Reasons.Values {
			if string(v.Name()) == name {
				val = v
			}
		}
		if val == nil {
			return nil, fmt.Errorf("審稿表：%s 不是 ErrorReason 的非零成員", name)
		}
		zh, ok := sentences[m.Config.SourceLocale][name]
		if !ok {
			return nil, fmt.Errorf("審稿表：%s 在 %s 沒有句子", name, httpTextDir)
		}
		screen, action := splitReasonComment(comment(val))
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s |\n", name,
			cell(strings.Join(reasonModules(comment(val), modules), "、")), cell(screen), cell(action), cell(zh.Message), cell(sentences["en"][name].Message))
	}
	return []byte(b.String()), nil
}

func cell(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}

func splitReasonComment(c string) (screen, action string) {
	flat := strings.ReplaceAll(c, "\n", " ")
	_, rest, ok := strings.Cut(flat, "：")
	if !ok {
		return "", flat
	}
	screen, action, _ = strings.Cut(rest, "。")
	return screen, action
}

func (s *Schema) methodModules() map[string]string {
	out := map[string]string{}
	s.files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		pkg := string(fd.Package())
		if !strings.HasPrefix(pkg, "hawkr.") {
			return true
		}
		short := strings.Split(pkg, ".")[1]
		for i := 0; i < fd.Services().Len(); i++ {
			ms := fd.Services().Get(i).Methods()
			for j := 0; j < ms.Len(); j++ {
				name := string(ms.Get(j).Name())
				if prev, dup := out[name]; dup && prev != short {
					out[name] = prev + "、" + short
					continue
				}
				out[name] = short
			}
		}
		return true
	})
	return out
}

var wordPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*`)

func reasonModules(c string, methods map[string]string) []string {
	seen := map[string]bool{}
	for _, w := range wordPattern.FindAllString(c, -1) {
		for _, mod := range strings.Split(methods[w], "、") {
			if mod != "" {
				seen[mod] = true
			}
		}
	}
	var out []string
	for mod := range seen {
		out = append(out, mod)
	}
	sort.Strings(out)
	return out
}
