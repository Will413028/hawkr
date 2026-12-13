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
		return 0, apperr.VersionConflict("the etag does not match the current version")
	}
	return v, nil
}

func RequiredVersion(s string) (int64, error) {
	if s == "" {
		return 0, Error(connect.CodeInvalidArgument, "%s", "修改必須帶讀取時拿到的 etag")
	}
	return VersionFromEtag(s)
}

func RequiredVersionField(s, path string) (int64, error) {
	if s == "" {
		return 0, WithFieldPaths(apperr.InvalidInputOn([]string{path}, "必須提供 etag"), FieldPaths{path: path})
	}
	return VersionFromEtag(s)
}
