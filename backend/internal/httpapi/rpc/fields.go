package rpc

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func UserFieldError(path string, m uitext.Message) error {
	return fieldError(path, apperr.ForUser(apperr.KindInvalidInput, m).On(path))
}

func DeveloperFieldError(path, message string) error {
	return fieldError(path, apperr.DeveloperOnly(apperr.KindInvalidInput, message).On(path))
}

func fieldError(path string, err error) error {
	key := fieldIndex.ReplaceAllString(path, "[]")
	return WithFieldPaths(err, FieldPaths{key: key})
}

func ParseUUID(path, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 {
		return uuid.UUID{}, DeveloperFieldError(path, path+" must be a valid ID")
	}
	return id, nil
}

func ParseID(path, raw string) (uuid.UUID, error) {
	id, err := ParseUUID(path, raw)
	if err == nil && id == uuid.Nil() {
		return uuid.Nil(), DeveloperFieldError(path, path+" must be a valid ID")
	}
	return id, err
}

func ParseEntityUUID[I any, P ids.Pointer[I]](path, raw string) (I, error) {
	id, err := ParseUUID(path, raw)
	return ids.From[I, P](id), err
}

func ParseEntityID[I any, P ids.Pointer[I]](path, raw string) (I, error) {
	id, err := ParseID(path, raw)
	return ids.From[I, P](id), err
}

func ParseOptional[T any](path, raw string, parse func(string, string) (T, error)) (*T, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := parse(path, raw)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func ParseRequestID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 || !requestid.IsV4(id) {
		return nil, DeveloperFieldError("request_id", "request_id must be a UUIDv4")
	}
	return &id, nil
}
