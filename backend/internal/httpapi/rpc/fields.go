package rpc

import (
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func FormatID(id int64) string { return strconv.FormatInt(id, 10) }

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

func ParseID(path, raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, DeveloperFieldError(path, path+" must be a valid ID")
	}
	return id, nil
}

func ParseUUID(path, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 {
		return uuid.UUID{}, DeveloperFieldError(path, path+" must be a valid ID")
	}
	return id, nil
}

func ParseAccountID(path, raw string) (uuid.UUID, error) {
	id, err := ParseUUID(path, raw)
	if err == nil && id == uuid.Nil() {
		return uuid.Nil(), DeveloperFieldError(path, path+" must be a valid ID")
	}
	return id, err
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
