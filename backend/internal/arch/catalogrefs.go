package arch

import (
	"regexp"
	"strings"
)

var (
	catalogHardDelete = regexp.MustCompile(`(?is)\bdelete\s+from\s+(only\s+)?(catalog\.)?(products|product_skus)\b`)
	truncateStatement = regexp.MustCompile(`(?i)\btruncate\s+[^;\n]*`)
	catalogRowTables  = regexp.MustCompile(`(?i)\b(products|product_skus)\b`)
	truncateCascade   = regexp.MustCompile(`(?i)\bcascade\b`)
)

func CatalogHardDeletes(path, src string) []string {
	if strings.HasSuffix(path, ".sql") {
		src = StripSQLComments(src)
	}
	src = quotedIdent.ReplaceAllStringFunc(src, func(m string) string { return strings.ReplaceAll(m[1:len(m)-1], `""`, `"`) })
	src = dottedSpace.ReplaceAllString(src, ".")
	hits := catalogHardDelete.FindAllString(src, -1)
	for _, stmt := range truncateStatement.FindAllString(src, -1) {
		if catalogRowTables.MatchString(stmt) || strings.Contains(strings.ToLower(stmt), "catalog.") && truncateCascade.MatchString(stmt) {
			hits = append(hits, stmt)
		}
	}
	return hits
}
