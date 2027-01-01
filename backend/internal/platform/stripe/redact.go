package stripe

import "regexp"

const redacted = "[REDACTED]"

var valuePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b[sr]k_[A-Za-z0-9_]+`),
	regexp.MustCompile(`\bwhsec_[A-Za-z0-9]+`),
	regexp.MustCompile(`[A-Za-z0-9_]*_secret_[A-Za-z0-9_]+`),
	regexp.MustCompile(`(?i)bearer\s+\S+`),
	regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`),
	regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`),
	regexp.MustCompile(`\+\d[\d ()\-]{7,}\d`),
}

func scrub(s string) string {
	for _, re := range valuePatterns {
		s = re.ReplaceAllString(s, redacted)
	}
	return s
}
