package rpc

import (
	"encoding/binary"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func EncodeTimeIDKey(at time.Time, id uuid.UUID) []byte {
	return append(binary.BigEndian.AppendUint64(nil, uint64(at.UnixNano())), id[:]...)
}

func DecodeTimeIDKey[I any, P ids.Pointer[I]](key []byte) (time.Time, I, error) {
	var id uuid.UUID
	var none I
	invalid := DeveloperError(connect.CodeInvalidArgument, "page_token cannot be used; start from the first page")
	if len(key) != 8+len(id) {
		return time.Time{}, none, invalid
	}
	copy(id[:], key[8:])
	if id == uuid.Nil() {
		return time.Time{}, none, invalid
	}
	at := time.Unix(0, int64(binary.BigEndian.Uint64(key))).UTC() //nolint:gosec // cursor restores the original signed bits
	return at, ids.From[I, P](id), nil
}
