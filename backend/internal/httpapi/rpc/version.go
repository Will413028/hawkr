package rpc

import (
	"strconv"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func Etag(version int64) string { return strconv.FormatInt(version, 10) }

func VersionFromEtag(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v <= 0 {
		return 0, apperr.DeveloperOnly(apperr.KindVersionConflict, "the etag does not match the current version")
	}
	return v, nil
}

func RequiredVersion(s string) (int64, error) {
	if s == "" {
		return 0, DeveloperError(connect.CodeInvalidArgument, "an update must carry the etag returned by the read")
	}
	return VersionFromEtag(s)
}

func RequiredVersionField(s, path string) (int64, error) {
	if s == "" {
		return 0, WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, "etag is required").On(path), FieldPaths{path: path})
	}
	return VersionFromEtag(s)
}
