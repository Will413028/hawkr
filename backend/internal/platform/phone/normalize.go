package phone

import "strings"

func NormalizeToLocal(value string) string {
	value = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(value)
	if strings.HasPrefix(value, "+886") {
		return "0" + strings.TrimPrefix(value[4:], "0")
	}
	if strings.HasPrefix(value, "886") {
		return "0" + strings.TrimPrefix(value[3:], "0")
	}
	return value
}

func Valid(value string) bool {
	if len(value) < 9 || len(value) > 10 || value[0] != '0' {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

var areaCodes = []string{"0800", "0809", "0826", "0836", "082", "037", "049", "089", "02", "03", "04", "05", "06", "07", "08", "09"}

func FormatWithAreaCode(value string) (formatted string, ok bool) {
	number, extension, hasExtension := strings.Cut(value, "#")
	if !digits(number) || (hasExtension && (len(extension) < 1 || len(extension) > 6 || !digits(extension))) {
		return "", false
	}
	for _, code := range areaCodes {
		if !strings.HasPrefix(number, code) {
			continue
		}
		subscriber := number[len(code):]
		if len(subscriber) < 5 || len(subscriber) > 8 {
			return "", false
		}
		formatted = code + "-" + subscriber
		if hasExtension {
			formatted += "#" + extension
		}
		return formatted, true
	}
	return "", false
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
