package rpc

import (
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func FormatID(id int64) string { return strconv.FormatInt(id, 10) }

func RequiredField(path, message string) error {
	return fieldError(path, apperr.InvalidInputOn([]string{path}, "%s", message))
}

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
		return 0, RequiredField(path, path+" 必須是有效的 ID")
	}
	return id, nil
}

func ParseUUID(path, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 {
		return uuid.UUID{}, RequiredField(path, path+" 必須是有效的 ID")
	}
	return id, nil
}

func ParseRequestID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 || !requestid.IsV4(id) {
		return nil, RequiredField("request_id", "request_id 必須是 UUIDv4")
	}
	return &id, nil
}
