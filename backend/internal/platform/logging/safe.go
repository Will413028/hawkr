package logging

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/platform/redact"
)

const pgDataExceptionClass = "22"

var emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`)

func SafeError(err error) string {
	s := err.Error()
	for _, e := range tree(err) {
		switch t := any(e).(type) {
		case *pgconn.PgError:
			if strings.HasPrefix(t.Code, pgDataExceptionClass) && t.Message != "" {
				s = strings.ReplaceAll(s, t.Message, "data exception")
			}
		case genai.APIError:
			s = replaceProviderText(s, t)
		case *genai.APIError:
			s = replaceProviderText(s, *t)
		case interface{ LogText() string }:
			s = strings.ReplaceAll(s, e.Error(), t.LogText())
		}
	}
	return scrub(s)
}

func tree(err error) []error {
	if v := reflect.ValueOf(err); err == nil || v.Kind() == reflect.Pointer && v.IsNil() {
		return nil
	}
	out := []error{err}
	switch t := any(err).(type) {
	case interface{ Unwrap() error }:
		out = append(out, tree(t.Unwrap())...)
	case interface{ Unwrap() []error }:
		for _, e := range t.Unwrap() {
			out = append(out, tree(e)...)
		}
	}
	return out
}

func replaceProviderText(s string, e genai.APIError) string {
	return strings.ReplaceAll(s, e.Error(), fmt.Sprintf("llm: provider HTTP %d %s", e.Code, e.Status))
}

func scrub(s string) string {
	return emailPattern.ReplaceAllStringFunc(s, redact.Email)
}
