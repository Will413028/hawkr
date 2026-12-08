package amego

import (
	"errors"
	"strconv"
	"strings"

	gobreaker "github.com/sony/gobreaker/v2"
)

type ErrorClass string

const (
	ClassRetryable ErrorClass = "RETRYABLE"

	ClassPermanent ErrorClass = "PERMANENT"

	ClassReconcile ErrorClass = "RECONCILE"

	ClassManual ErrorClass = "MANUAL"
)

const (
	ErrorKindTimeout  = "TIMEOUT"
	ErrorKindConn     = "CONNECTION"
	ErrorKindProvider = "PROVIDER_ERROR"
	ErrorKindDecode   = "DECODE"
)

const CodeEnvGuard = "ENV_GUARD"

const CodeOther = "other"

const amegoReissuingMarker = "註銷重開中"

type APIError struct {
	Endpoint string

	Code string

	Msg        string
	Class      ErrorClass
	Kind       string
	HTTPStatus int

	SellerActionRequired bool

	AccountLevel bool

	SuccessEquivalent bool

	NotFound bool

	KnownCode bool

	wrapped error
}

func (e *APIError) Error() string {
	var b strings.Builder
	b.WriteString("amego: ")
	if e.Endpoint != "" {
		b.WriteString(e.Endpoint)
		b.WriteString(": ")
	}
	b.WriteString("code=")
	b.WriteString(e.Code)
	b.WriteString(" class=")
	b.WriteString(string(e.Class))
	if e.Kind != "" {
		b.WriteString(" kind=")
		b.WriteString(e.Kind)
	}
	if e.Msg != "" {
		b.WriteString(" msg=")
		b.WriteString(e.Msg)
	}
	return b.String()
}

func (e *APIError) Unwrap() error { return e.wrapped }

func (e *APIError) MetricCodeLabel() string {
	if e.KnownCode {
		return e.Code
	}
	return CodeOther
}

type classification struct {
	class             ErrorClass
	sellerAction      bool
	accountLevel      bool
	successEquivalent bool
	notFound          bool
	breaker           bool
	known             bool
}

var genericCodes = map[string]classification{
	"10": {class: ClassRetryable, breaker: true, known: true},
	"11": {class: ClassPermanent, known: true},
	"12": {class: ClassManual, accountLevel: true, known: true},
	"13": {class: ClassManual, accountLevel: true, known: true},
	"14": {class: ClassRetryable, breaker: true, known: true},
	"15": {class: ClassRetryable, known: true},
	"16": {class: ClassPermanent, known: true},
	"17": {class: ClassPermanent, known: true},
	"18": {class: ClassRetryable, breaker: true, known: true},
	"19": {class: ClassManual, accountLevel: true, known: true},
	"20": {class: ClassPermanent, known: true},
	"21": {class: ClassRetryable, breaker: true, known: true},
	"22": {class: ClassManual, accountLevel: true, known: true},
	"23": {class: ClassPermanent, known: true},

	"51": {class: ClassPermanent, known: true},
	"52": {class: ClassRetryable, known: true},
	"71": {class: ClassPermanent, notFound: true, known: true},
	"34": {class: ClassPermanent, known: true},
	"99": {class: ClassManual, known: true},
}

var exactCodes = map[string]classification{
	"3040111": {class: ClassManual, sellerAction: true, known: true},
	"3040191": {class: ClassManual, sellerAction: true, known: true},
	"3040112": {class: ClassPermanent, known: true},
	"3040113": {class: ClassPermanent, known: true},

	"3050113": {class: ClassPermanent, known: true},
	"3050121": {class: ClassRetryable, known: true},
	"3050131": {class: ClassRetryable, known: true},
	"3050122": {class: ClassReconcile, successEquivalent: true, known: true},
	"3050123": {class: ClassManual, known: true},
	"3050125": {class: ClassPermanent, known: true},
	"3050126": {class: ClassPermanent, known: true},
	"3050141": {class: ClassPermanent, known: true},

	"4040161": {class: ClassReconcile, successEquivalent: true, known: true},
	"4040171": {class: ClassPermanent, known: true},
	"4040173": {class: ClassPermanent, known: true},

	"4050132": {class: ClassReconcile, successEquivalent: true, known: true},
	"4050135": {class: ClassManual, known: true},
	"4050141": {class: ClassRetryable, known: true},
	"4050131": {class: ClassRetryable, known: true},

	"9000111": {class: ClassPermanent, known: true},
	"9000112": {class: ClassPermanent, known: true},
	"9000113": {class: ClassPermanent, known: true},
}

var codeRanges = []struct {
	lo, hi int
	cls    classification
}{
	{3040121, 3040163, classification{class: ClassPermanent, known: true}},
	{3040172, 3040184, classification{class: ClassPermanent, known: true}},
	{3050121, 3050141, classification{class: ClassPermanent, known: true}},
	{4040121, 4040145, classification{class: ClassPermanent, known: true}},
	{4040151, 4040163, classification{class: ClassPermanent, known: true}},
	{4050131, 4050141, classification{class: ClassPermanent, known: true}},
}

func classify(endpoint, code, msg string) classification {
	if code == "3040171" {
		if strings.Contains(msg, amegoReissuingMarker) {
			return classification{class: ClassRetryable, known: true}
		}
		return classification{class: ClassReconcile, successEquivalent: true, known: true}
	}
	if c, ok := exactCodes[code]; ok {
		return c
	}
	if c, ok := genericCodes[code]; ok {
		return c
	}
	if n, err := strconv.Atoi(code); err == nil {
		for _, r := range codeRanges {
			if n >= r.lo && n <= r.hi {
				return r.cls
			}
		}
	}
	_ = endpoint
	return classification{class: ClassReconcile}
}

func newProviderError(endpoint, code, msg string, httpStatus int) *APIError {
	c := classify(endpoint, code, msg)
	return &APIError{
		Endpoint:             endpoint,
		Code:                 code,
		Msg:                  msg,
		Class:                c.class,
		Kind:                 ErrorKindProvider,
		HTTPStatus:           httpStatus,
		SellerActionRequired: c.sellerAction,
		AccountLevel:         c.accountLevel,
		SuccessEquivalent:    c.successEquivalent,
		NotFound:             c.notFound,
		KnownCode:            c.known,
	}
}

func countsTowardBreaker(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return true
	}
	switch apiErr.Kind {
	case ErrorKindTimeout, ErrorKindConn, ErrorKindDecode:
		return true
	case ErrorKindProvider:
		c := classify(apiErr.Endpoint, apiErr.Code, apiErr.Msg)
		return c.breaker
	default:
		return false
	}
}

func isExcludedFromBreaker(err error) bool { return !countsTowardBreaker(err) }

func asOpenStateError(endpoint string, err error) *APIError {
	if !errors.Is(err, gobreaker.ErrOpenState) && !errors.Is(err, gobreaker.ErrTooManyRequests) {
		return nil
	}
	return &APIError{
		Endpoint: endpoint,
		Code:     "BREAKER_OPEN",
		Msg:      err.Error(),
		Class:    ClassRetryable,
		Kind:     ErrorKindConn,
		wrapped:  err,
	}
}
