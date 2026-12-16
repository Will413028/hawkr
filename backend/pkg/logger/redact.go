package logger

import (
	"errors"
	"regexp"
	"strings"

	"go.uber.org/zap/zapcore"
)

var sensitiveQueryParamPattern = regexp.MustCompile(
	`(?i)(key|password|passwd|token|apikey|api_key|secret|credential)=[^&\s"]+`,
)

var urlUserinfoPattern = regexp.MustCompile(`://[^/\s@]+:[^/\s@]+@`)

func redactSecrets(s string) string {
	if !strings.ContainsAny(s, "=@") {
		return s
	}
	s = sensitiveQueryParamPattern.ReplaceAllString(s, "${1}=REDACTED")
	s = urlUserinfoPattern.ReplaceAllString(s, "://REDACTED@")
	return s
}

type redactingCore struct {
	zapcore.Core
}

func newRedactingCore(core zapcore.Core) zapcore.Core {
	return &redactingCore{Core: core}
}

func (c *redactingCore) With(fields []zapcore.Field) zapcore.Core {
	return &redactingCore{Core: c.Core.With(redactFields(fields))}
}

func (c *redactingCore) Check(entry zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return ce.AddCore(entry, c)
	}
	return ce
}

func (c *redactingCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	entry.Message = redactSecrets(entry.Message)
	return c.Core.Write(entry, redactFields(fields))
}

func redactFields(fields []zapcore.Field) []zapcore.Field {
	out := make([]zapcore.Field, len(fields))
	for i, f := range fields {
		out[i] = redactField(f)
	}
	return out
}

func redactField(f zapcore.Field) zapcore.Field {
	switch f.Type {
	case zapcore.StringType:
		f.String = redactSecrets(f.String)
		return f
	case zapcore.ErrorType:
		if err, ok := f.Interface.(error); ok && err != nil {
			if redacted := redactSecrets(err.Error()); redacted != err.Error() {
				f.Interface = errors.New(redacted)
			}
		}
		return f
	default:
		return f
	}
}
