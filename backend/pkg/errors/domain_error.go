package errors

import (
	stderrors "errors"
	"fmt"
)

type ErrorCode int

const (
	CodeUnknown      ErrorCode = 500
	CodeNotFound     ErrorCode = 404
	CodeConflict     ErrorCode = 409
	CodeInvalidInput ErrorCode = 400
	CodeUnauthorized ErrorCode = 401
	CodeForbidden    ErrorCode = 403
	CodeUnavailable  ErrorCode = 503

	CodePreconditionFailed ErrorCode = 428

	CodeInvalidTransition ErrorCode = 1200
)

type DomainCoder interface {
	DomainCode() int
	DomainMessage() string
}

type DomainError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *DomainError) Unwrap() error {
	return e.Cause
}

func (e *DomainError) DomainCode() int {
	return int(e.Code)
}

func (e *DomainError) DomainMessage() string {
	return e.Message
}

func New(code ErrorCode, message string) *DomainError {
	return &DomainError{Code: code, Message: message}
}

func Wrap(code ErrorCode, message string, cause error) *DomainError {
	return &DomainError{Code: code, Message: message, Cause: cause}
}

func NewNotFound(message string) *DomainError {
	return &DomainError{Code: CodeNotFound, Message: message}
}

func NewConflict(message string) *DomainError {
	return &DomainError{Code: CodeConflict, Message: message}
}

func NewInvalidInput(message string) *DomainError {
	return &DomainError{Code: CodeInvalidInput, Message: message}
}

func NewUnauthorized(message string) *DomainError {
	return &DomainError{Code: CodeUnauthorized, Message: message}
}

func NewForbidden(message string) *DomainError {
	return &DomainError{Code: CodeForbidden, Message: message}
}

func NewInvalidTransition(message string) *DomainError {
	return &DomainError{Code: CodeInvalidTransition, Message: message}
}

func NewPreconditionFailed(message string) *DomainError {
	return &DomainError{Code: CodePreconditionFailed, Message: message}
}

func NewUnavailable(message string) *DomainError {
	return &DomainError{Code: CodeUnavailable, Message: message}
}

func NewBusiness(code int32, message string) *DomainError {
	return &DomainError{Code: ErrorCode(code), Message: message}
}

func IsDomainError(err error) bool {
	var de *DomainError
	if stderrors.As(err, &de) {
		return true
	}
	var dc DomainCoder
	return stderrors.As(err, &dc)
}

func IsNotFound(err error) bool {
	return GetCode(err) == CodeNotFound
}

func IsCode(err error, code int32) bool {
	return GetCode(err) == ErrorCode(code)
}

func GetCode(err error) ErrorCode {
	var de *DomainError
	if stderrors.As(err, &de) {
		return de.Code
	}
	var dc DomainCoder
	if stderrors.As(err, &dc) {
		return ErrorCode(dc.DomainCode())
	}
	return CodeUnknown
}
