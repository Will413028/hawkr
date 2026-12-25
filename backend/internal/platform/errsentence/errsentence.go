package errsentence

import (
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func Of(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		m, _ := ae.UserSentence()
		return m.String()
	}
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			continue
		}
		if lm, ok := v.(*errdetails.LocalizedMessage); ok {
			return lm.GetMessage()
		}
	}
	return ""
}

func OfField(v apperr.FieldViolation) string {
	m, _ := v.Sentence()
	return m.String()
}
