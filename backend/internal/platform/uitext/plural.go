package uitext

func PluralCategory(l Locale, n int) string {
	if l == EN && n == 1 {
		return "one"
	}
	return "other"
}
