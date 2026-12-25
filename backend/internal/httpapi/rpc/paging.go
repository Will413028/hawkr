package rpc

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"connectrpc.com/connect"
)

const pageTokenVersion = 1

func EncodePageToken(scope string, key []byte) string {
	if key == nil {
		return ""
	}
	b := make([]byte, 0, 1+scopeLen+len(key))
	b = append(b, pageTokenVersion)
	b = append(b, scopeHash(scope)...)
	b = append(b, key...)
	return base64.RawURLEncoding.EncodeToString(b)
}

func DecodePageToken(scope, token string) ([]byte, error) {
	if token == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) <= 1+scopeLen || b[0] != pageTokenVersion || !bytes.Equal(b[1:1+scopeLen], scopeHash(scope)) {
		return nil, DeveloperError(connect.CodeInvalidArgument, "page_token was not returned by the previous page of this query; start from the first page")
	}
	return b[1+scopeLen:], nil
}

const scopeLen = 8

func scopeHash(scope string) []byte {
	h := sha256.Sum256([]byte(scope))
	return h[:scopeLen]
}

func PageCursor[T any](scope, token string) (*T, error) {
	data, err := DecodePageToken(scope, token)
	if err != nil || data == nil {
		return nil, err
	}
	var cursor T
	if err := json.Unmarshal(data, &cursor); err != nil {
		return nil, DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	return &cursor, nil
}

func TokenFor(scope string, cursor any) string {
	data, _ := json.Marshal(cursor)
	return EncodePageToken(scope, data)
}

func ValidCursor[T interface{ Valid() bool }](scope, token string) (*T, error) {
	c, err := PageCursor[T](scope, token)
	if err != nil || c == nil {
		return nil, err
	}
	if !(*c).Valid() {
		return nil, DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	return c, nil
}

func PageScope(procedure string, ownerID int64) string {
	return FilterScope(procedure, strconv.FormatInt(ownerID, 10))
}

func FilterScope(procedure string, filters ...string) string {
	return strings.Join(append([]string{procedure}, filters...), "\x00")
}
