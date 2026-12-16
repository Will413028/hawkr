package pgxutil

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func DateParam(value *time.Time) pgtype.Date {
	if value == nil || value.IsZero() {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *value, Valid: true}
}

func DateValue(value pgtype.Date) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func TimestamptzParam(value time.Time) pgtype.Timestamptz {
	if value.IsZero() {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func JSONBytes(value json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return nil
	}
	return value
}

func JSONRawMessage(value []byte) json.RawMessage {
	if len(value) == 0 {
		return nil
	}
	return json.RawMessage(value)
}
