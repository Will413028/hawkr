package delegation

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
)

type Formatter string

const (
	FormatterPlain     Formatter = "plain"
	FormatterQty       Formatter = "qty"
	FormatterMoney     Formatter = "money"
	FormatterBool      Formatter = "bool"
	FormatterObjectKey Formatter = "objectKey"
	FormatterTruncate  Formatter = "truncate"
	FormatterEnum      Formatter = "enum"
)

type FieldRule struct {
	Label string

	Formatter Formatter

	Arg string

	InSnapshot bool
}

var DelegationDiffRules = map[string]map[string]FieldRule{
	"storefront": {
		"name":          {Label: "店家名稱", Formatter: FormatterPlain, InSnapshot: true},
		"description":   {Label: "店家介紹", Formatter: FormatterTruncate, Arg: "60", InSnapshot: true},
		"prize":         {Label: "獲獎紀錄", Formatter: FormatterTruncate, Arg: "60", InSnapshot: true},
		"contactPhone":  {Label: "聯絡電話", Formatter: FormatterPlain, InSnapshot: true},
		"city":          {Label: "縣市", Formatter: FormatterPlain, InSnapshot: true},
		"district":      {Label: "鄉鎮市區", Formatter: FormatterPlain, InSnapshot: true},
		"addressDetail": {Label: "詳細地址", Formatter: FormatterPlain, InSnapshot: true},
		"websiteUrl":    {Label: "官方網站", Formatter: FormatterTruncate, Arg: "60", InSnapshot: true},
		"logoKey":       {Label: "商店 Logo", Formatter: FormatterObjectKey, InSnapshot: true},
		"coverKey":      {Label: "商店封面", Formatter: FormatterObjectKey, InSnapshot: true},
	},
	"product": {
		"name":           {Label: "商品名稱", Formatter: FormatterPlain, InSnapshot: true},
		"categoryName":   {Label: "商品分類", Formatter: FormatterPlain, InSnapshot: true},
		"description":    {Label: "商品介紹", Formatter: FormatterTruncate, Arg: "60", InSnapshot: true},
		"origin":         {Label: "產地", Formatter: FormatterPlain, InSnapshot: true},
		"status":         {Label: "發布狀態", Formatter: FormatterEnum, Arg: "ProductStatus", InSnapshot: true},
		"priceMin":       {Label: "最低售價", Formatter: FormatterMoney, InSnapshot: true},
		"priceMax":       {Label: "最高售價", Formatter: FormatterMoney, InSnapshot: true},
		"stockQty":       {Label: "庫存數量", Formatter: FormatterQty, Arg: "件", InSnapshot: true},
		"skus":           {Label: "商品規格", Formatter: FormatterQty, Arg: "項", InSnapshot: true},
		"images":         {Label: "商品圖片", Formatter: FormatterQty, Arg: "張", InSnapshot: true},
		"hashtags":       {Label: "主題標籤", Formatter: FormatterTruncate, Arg: "60", InSnapshot: true},
		"certifications": {Label: "產品驗證", Formatter: FormatterEnum, Arg: "CertificationType", InSnapshot: true},
	},
	"order": {},
}

func Project(resourceType string, resource map[string]any) map[string]any {
	rules, ok := DelegationDiffRules[resourceType]
	if !ok || len(resource) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(rules))
	for field, rule := range rules {
		if !rule.InSnapshot {
			continue
		}
		if v, present := resource[field]; present {
			out[field] = v
		}
	}
	return out
}

func ScopeProductStatus() []string { return []string{"status"} }

func Diff(resourceType string, before, after map[string]any, scope []string) []*accountpb.ChangedField {
	rules, ok := DelegationDiffRules[resourceType]
	if !ok {
		return nil
	}
	fields := make([]string, 0, len(rules))
	if len(scope) == 0 {
		for f := range rules {
			fields = append(fields, f)
		}
	} else {
		for _, f := range scope {
			if _, registered := rules[f]; registered {
				fields = append(fields, f)
			}
		}
	}

	sort.Strings(fields)

	out := make([]*accountpb.ChangedField, 0, len(fields))
	for _, field := range fields {
		rule := rules[field]
		bv, bok := before[field]
		av, aok := after[field]
		if !bok && !aok {
			continue
		}
		if bok && aok && rawEqual(bv, av) {
			continue
		}
		beforeText, afterText := format(rule, bv, bok), format(rule, av, aok)
		if (!bok || !aok) && beforeText == afterText {
			continue
		}
		out = append(out, &accountpb.ChangedField{
			Field:  field,
			Label:  rule.Label,
			Before: beforeText,
			After:  afterText,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func rawEqual(a, b any) bool {
	return rawString(a) == rawString(b)
}

func rawString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case int32:
		return strconv.FormatInt(int64(t), 10)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func format(rule FieldRule, v any, present bool) string {
	if !present {
		v = nil
	}
	raw := rawString(v)
	switch rule.Formatter {
	case FormatterQty:
		n := raw
		if n == "" {
			n = "0"
		}
		return n + " " + rule.Arg
	case FormatterMoney:
		n := raw
		if n == "" {
			n = "0"
		}
		return "NT$ " + groupThousands(n)
	case FormatterBool:
		if raw == "true" {
			return "是"
		}
		return "否"
	case FormatterObjectKey:
		if raw == "" {
			return "—"
		}
		if i := strings.LastIndex(raw, "/"); i >= 0 && i+1 < len(raw) {
			return raw[i+1:]
		}
		return raw
	case FormatterTruncate:
		if raw == "" {
			return "—"
		}
		limit, err := strconv.Atoi(rule.Arg)
		if err != nil || limit <= 0 {
			return raw
		}
		runes := []rune(raw)
		if len(runes) <= limit {
			return raw
		}
		return string(runes[:limit]) + "…"
	case FormatterEnum:
		if raw == "" {
			return "—"
		}
		return enumLabelList(rule.Arg, raw)
	default:
		if raw == "" {
			return "—"
		}
		return raw
	}
}

func enumLabelList(enumName, raw string) string {
	parts := strings.Split(raw, "、")
	for i, p := range parts {
		parts[i] = enumLabel(enumName, p)
	}
	return strings.Join(parts, "、")
}

func enumLabel(enumName, value string) string {
	switch enumName {
	case "ProductStatus":
		return codemeta.ProductStatusLabel(value)
	case "OrderStatus":
		return codemeta.OrderStatusLabel(value)
	case "DelegationAuditAction":
		return codemeta.DelegationAuditActionLabel(value)
	case "DelegationReasonCode":
		return codemeta.DelegationReasonCodeLabel(value)
	case "CertificationType":
		return codemeta.CertificationTypeLabel(value)
	default:
		return value
	}
}

func groupThousands(n string) string {
	neg := strings.HasPrefix(n, "-")
	n = strings.TrimPrefix(n, "-")
	intPart, frac := n, ""
	if i := strings.IndexByte(n, '.'); i >= 0 {
		intPart, frac = n[:i], n[i:]
	}
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String() + frac
	if neg {
		return "-" + out
	}
	return out
}

const snapshotMaxBytes = 64 * 1024

func MarshalSnapshot(projection map[string]any) (payload string, oversize bool) {
	if len(projection) == 0 {
		return "", false
	}
	b, err := json.Marshal(projection)
	if err != nil {
		return placeholderSnapshot(projection, 0), true
	}
	if len(b) > snapshotMaxBytes {
		return placeholderSnapshot(projection, len(b)), true
	}
	return string(b), false
}

func placeholderSnapshot(projection map[string]any, originalBytes int) string {
	fields := make([]string, 0, len(projection))
	for f := range projection {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	b, err := json.Marshal(map[string]any{
		"_truncated":     true,
		"_reason":        "snapshot_too_large",
		"_originalBytes": originalBytes,
		"_fields":        fields,
	})
	if err != nil {
		return `{"_truncated":true,"_reason":"snapshot_too_large"}`
	}
	return string(b)
}
