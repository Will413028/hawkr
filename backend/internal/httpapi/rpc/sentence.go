package rpc

import (
	"errors"
	"maps"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func parseError(path, developer string, sentence uitext.Message) error {
	return fieldError(path, apperr.WithCause(apperr.ForUser(apperr.KindInvalidInput, sentence).On(path), errors.New(developer)))
}

func userCopy(ae *apperr.Error, m uitext.Message) *apperr.Error {
	out := apperr.ForUser(ae.Kind(), m)
	for _, v := range ae.FieldViolations() {
		out = out.On(v.Field)
	}
	if ae.Reason != (apperr.Reason{}) {
		out.Reason = ae.Reason
	}
	out.Metadata = maps.Clone(ae.Metadata)
	out.RetryAfter = ae.RetryAfter
	return out
}

func typedSentence(l uitext.Locale, err error) (uitext.Message, bool) {
	var reasonErr *auditreason.Error
	var revealErr *reveal.Error
	switch {
	case errors.As(err, &reasonErr):
		return auditReasonSentence(l, reasonErr.Problem), true
	case errors.As(err, &revealErr):
		return revealSentence(l, revealErr), true
	}
	return uitext.Message{}, false
}

func auditReasonSentence(l uitext.Locale, p auditreason.Problem) uitext.Message {
	switch p {
	case auditreason.ReasonMissing:
	case auditreason.ReasonTooLong:
		return text.CommonReasonTooLong(l, text.CommonReasonTooLongArgs{Max: auditreason.MaxRunes})
	case auditreason.CommentTooLong:
		return text.CommonNoteTooLong(l, text.CommonNoteTooLongArgs{Max: auditreason.MaxRunes})
	}
	return text.CommonReasonRequired(l)
}

func revealSentence(l uitext.Locale, e *reveal.Error) uitext.Message {
	switch e.CaseReference {
	case auditreason.CaseReferenceEdgeSpace:
		return text.CommonCaseReferenceEdgeSpace(l)
	case auditreason.CaseReferenceLength:
		return text.CommonCaseReferenceLength(l, text.CommonCaseReferenceLengthArgs{Min: auditreason.MinCaseReferenceRunes, Max: auditreason.MaxCaseReferenceRunes})
	case auditreason.CaseReferenceControlCharacter:
		return text.CommonCaseReferenceControlCharacter(l)
	case auditreason.CaseReferenceNoDigit:
		return text.CommonCaseReferenceDigitRequired(l)
	case auditreason.CaseReferenceOK:
	}
	return text.CommonRevealReasonRequired()
}
