package rpc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const errorDomain = "hawkr"

var failOnUnrendered = testing.Testing

func LocalizedMessage(m uitext.Message) *errdetails.LocalizedMessage {
	return &errdetails.LocalizedMessage{Locale: string(m.Lang()), Message: m.String()}
}

func localized(sentence string, locale uitext.Locale) *errdetails.LocalizedMessage {
	return &errdetails.LocalizedMessage{Locale: string(locale), Message: sentence}
}

func CommonText(ctx context.Context, code connect.Code) uitext.Message {
	m, _ := uitext.For(uitext.LocaleFrom(ctx)).CommonError(strings.ToUpper(code.String()))
	return m
}

func CommonError(ctx context.Context, code connect.Code) *connect.Error {
	return toConnect(ctx, userError(code, CommonText(ctx, code))).err
}

func CommonFailure(ctx context.Context, code connect.Code) error {
	return userError(code, CommonText(ctx, code))
}

type transportError struct {
	code      connect.Code
	message   string
	localized uitext.Message
}

func (e *transportError) Error() string { return e.code.String() + ": " + e.message }

func Error(code connect.Code, format string, args ...any) error {
	return &transportError{code: code, message: fmt.Sprintf(format, args...)}
}

func DeveloperError(code connect.Code, message string) error {
	return &transportError{code: code, message: message}
}

func UserError(code connect.Code, m uitext.Message) *connect.Error {
	return toConnect(context.Background(), userError(code, m)).err
}

func ConnectError(ctx context.Context, err error) *connect.Error {
	return toConnect(ctx, err).err
}

func RetryLater(ctx context.Context, wait time.Duration) *connect.Error {
	ce := CommonError(ctx, connect.CodeResourceExhausted)
	addDetail(ce, &errdetails.RetryInfo{RetryDelay: durationpb.New(wait)})
	return ce
}

func userError(code connect.Code, m uitext.Message) error {
	return &transportError{code: code, message: m.String(), localized: m}
}

var kindCodes = map[apperr.Kind]connect.Code{
	apperr.KindInvalidInput:       connect.CodeInvalidArgument,
	apperr.KindNotFound:           connect.CodeNotFound,
	apperr.KindVersionConflict:    connect.CodeAborted,
	apperr.KindAlreadyExists:      connect.CodeAlreadyExists,
	apperr.KindFailedPrecondition: connect.CodeFailedPrecondition,
	apperr.KindUnauthenticated:    connect.CodeUnauthenticated,
	apperr.KindPermissionDenied:   connect.CodePermissionDenied,
	apperr.KindUnavailable:        connect.CodeUnavailable,
	apperr.KindResourceExhausted:  connect.CodeResourceExhausted,
}

type converted struct {
	err      *connect.Error
	internal bool
	unmapped []string

	dbTimeLimit bool

	unrendered apperr.Reason
}

func toConnect(ctx context.Context, err error) converted {
	if err == nil {
		return converted{}
	}
	var re *replayedError
	if errors.As(err, &re) {
		return converted{err: re.ce}
	}
	var te *transportError
	if errors.As(err, &te) {
		ce := connect.NewError(te.code, errors.New(te.message))
		if te.localized.String() != "" {
			addDetail(ce, LocalizedMessage(te.localized))
		}
		return converted{err: ce}
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		if code, ok := kindCodes[ae.Kind()]; ok {
			var fp *fieldPathsError
			var paths FieldPaths
			if errors.As(err, &fp) {
				paths = fp.paths
			}
			var re *requestError
			var desc protoreflect.MessageDescriptor
			if errors.As(err, &re) {
				desc = re.desc
			}
			ce, unmapped, unrendered := fromAppErr(ctx, code, ae, paths, desc)
			return converted{err: ce, unmapped: unmapped, unrendered: unrendered, internal: unrendered != (apperr.Reason{})}
		}
	}
	switch {
	case errors.Is(err, context.Canceled):
		return converted{err: connect.NewError(connect.CodeCanceled, err)}
	case errors.Is(err, context.DeadlineExceeded):
		m := CommonText(ctx, connect.CodeDeadlineExceeded)
		ce := connect.NewError(connect.CodeDeadlineExceeded, errors.New(m.String()))
		addDetail(ce, LocalizedMessage(m))
		return converted{err: ce}
	case db.IsTimeLimit(err):
		m := CommonText(ctx, connect.CodeUnavailable)
		ce := connect.NewError(connect.CodeUnavailable, errors.New(m.String()))
		addDetail(ce, LocalizedMessage(m))
		return converted{err: ce, dbTimeLimit: true}
	}
	return converted{err: connect.NewError(connect.CodeInternal, errors.New(CommonText(ctx, connect.CodeInternal).String())), internal: true}
}

func fromAppErr(ctx context.Context, code connect.Code, ae *apperr.Error, paths FieldPaths, request protoreflect.MessageDescriptor) (*connect.Error, []string, apperr.Reason) {
	ce := connect.NewError(code, errors.New(ae.Message))
	var unrendered apperr.Reason
	var reasonText *errdetails.LocalizedMessage
	if ae.Reason != (apperr.Reason{}) {
		ae.AssertDeveloperMessage()
		addDetail(ce, &errdetails.ErrorInfo{Reason: ae.Reason.String(), Domain: errorDomain, Metadata: ae.Metadata})
	}
	switch sentence, locale, ok := ae.UserSentence(); {
	case ok:
		addDetail(ce, localized(sentence, locale))
	case ae.Reason != (apperr.Reason{}):
		if m, ok := reasonSentence(uitext.LocaleFrom(ctx), ae.Reason, ae.Metadata); ok {
			reasonText = LocalizedMessage(m)
			addDetail(ce, reasonText)
		} else {
			if failOnUnrendered() {
				panic(fmt.Sprintf("rpc: reason %s has no sentence that renders from metadata %v", ae.Reason, ae.Metadata))
			}
			unrendered = ae.Reason
			addDetail(ce, LocalizedMessage(CommonText(ctx, connect.CodeInternal)))
		}
	}
	if ae.RetryAfter > 0 {
		addDetail(ce, &errdetails.RetryInfo{RetryDelay: durationpb.New(ae.RetryAfter)})
	}
	var violations []*errdetails.BadRequest_FieldViolation
	var unmapped []string
	for _, v := range ae.FieldViolations() {
		path, ok := paths.path(v.Field)
		if !ok {
			path, ok = sameNameField(request, v.Field)
		}
		if !ok {
			unmapped = append(unmapped, v.Field)
			continue
		}
		var lm *errdetails.LocalizedMessage
		switch sentence, locale, ok := v.Sentence(); {
		case ok:
			lm = localized(sentence, locale)
		case reasonText != nil:
			lm = reasonText
		default:
			lm = LocalizedMessage(CommonText(ctx, code))
		}
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:            path,
			Description:      v.Message(),
			LocalizedMessage: lm,
		})
	}
	if len(violations) > 0 {
		addDetail(ce, &errdetails.BadRequest{FieldViolations: violations})
	}
	return ce, unmapped, unrendered
}

func ReasonSentence(l uitext.Locale, reason string) (uitext.Message, bool) {
	return text.Reason(l, reason, nil)
}

func reasonSentence(l uitext.Locale, reason apperr.Reason, metadata map[string]string) (uitext.Message, bool) {
	if reason == (apperr.Reason{}) {
		return uitext.Message{}, false
	}
	return text.Reason(l, reason.String(), metadata)
}

func addDetail(ce *connect.Error, m proto.Message) {
	d, err := connect.NewErrorDetail(m)
	if err != nil {
		panic(err)
	}
	ce.AddDetail(d)
}

type FieldPaths map[string]string

func sameNameField(request protoreflect.MessageDescriptor, field string) (string, bool) {
	if request == nil || field == "" {
		return "", false
	}
	for _, r := range field {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", false
		}
	}
	name := snakeCase(field)
	if request.Fields().ByName(protoreflect.Name(name)) == nil {
		return "", false
	}
	return name, true
}

func snakeCase(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		upper := r >= 'A' && r <= 'Z'
		if upper && i > 0 {
			prev := rs[i-1]
			prevLowerOrDigit := prev >= 'a' && prev <= 'z' || prev >= '0' && prev <= '9'
			nextLower := i+1 < len(rs) && rs[i+1] >= 'a' && rs[i+1] <= 'z'
			if prevLowerOrDigit || (prev >= 'A' && prev <= 'Z' && nextLower) {
				b.WriteByte('_')
			}
		}
		if upper {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

type requestError struct {
	err  error
	desc protoreflect.MessageDescriptor
}

func (e *requestError) Error() string { return e.err.Error() }
func (e *requestError) Unwrap() error { return e.err }

func withRequest(err error, req any) error {
	if err == nil {
		return nil
	}
	if m, ok := req.(proto.Message); ok {
		return &requestError{err: err, desc: m.ProtoReflect().Descriptor()}
	}
	return err
}

func WithFieldPaths(err error, paths FieldPaths) error {
	if err == nil {
		return nil
	}
	return &fieldPathsError{err: err, paths: paths}
}

type fieldPathsError struct {
	err   error
	paths FieldPaths
}

func (e *fieldPathsError) Error() string { return e.err.Error() }
func (e *fieldPathsError) Unwrap() error { return e.err }

var fieldIndex = regexp.MustCompile(`\[\d+\]`)

func (p FieldPaths) path(field string) (string, bool) {
	indexes := fieldIndex.FindAllString(field, -1)
	key := fieldIndex.ReplaceAllString(field, "[]")
	path, ok := p[key]
	if !ok && !strings.HasSuffix(key, "[]") {
		if elem, found := p[key+"[]"]; found {
			path, ok = strings.CutSuffix(elem, "[]")
		}
	}
	if !ok || strings.Count(path, "[]") != len(indexes) {
		return "", false
	}
	for _, i := range indexes {
		path = strings.Replace(path, "[]", i, 1)
	}
	return path, true
}

func CheckFieldPaths(desc protoreflect.MessageDescriptor, paths FieldPaths) []string {
	var missing []string
	for _, path := range paths {
		if !pathExists(desc, path) {
			missing = append(missing, path)
		}
	}
	slices.Sort(missing)
	return missing
}

func pathExists(desc protoreflect.MessageDescriptor, path string) bool {
	parts := strings.Split(path, ".")
	for i, p := range parts {
		name, indexed := strings.CutSuffix(p, "[]")
		f := desc.Fields().ByName(protoreflect.Name(name))
		if f == nil || (indexed && !f.IsList()) {
			return false
		}
		if i == len(parts)-1 {
			return true
		}
		if f.IsList() && !indexed {
			return false
		}
		if f.Kind() != protoreflect.MessageKind {
			return false
		}
		desc = f.Message()
	}
	return false
}
