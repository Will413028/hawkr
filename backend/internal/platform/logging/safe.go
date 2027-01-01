package logging

import (
	"errors"
	"fmt"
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
	var pg *pgconn.PgError
	if errors.As(err, &pg) && strings.HasPrefix(pg.Code, pgDataExceptionClass) && pg.Message != "" {
		s = strings.ReplaceAll(s, pg.Message, "data exception")
	}
	var described interface {
		error
		LogText() string
	}
	if errors.As(err, &described) {
		s = strings.ReplaceAll(s, described.Error(), described.LogText())
	}
	var value genai.APIError
	if errors.As(err, &value) {
		s = replaceProviderText(s, value)
	}
	var pointer *genai.APIError
	if errors.As(err, &pointer) && pointer != nil {
		s = replaceProviderText(s, *pointer)
	}
	return scrub(s)
}

func replaceProviderText(s string, e genai.APIError) string {
	return strings.ReplaceAll(s, e.Error(), fmt.Sprintf("llm: provider HTTP %d %s", e.Code, e.Status))
}

func scrub(s string) string {
	return emailPattern.ReplaceAllStringFunc(s, redact.Email)
}
