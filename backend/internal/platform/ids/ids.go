package ids

import (
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
)

type ID[T any] struct {
	_ [0]*T
	u uuid.UUID
}

type Pointer[I any] interface {
	*I
	set(uuid.UUID)
}

var errNull = errors.New("ids：NULL 不能掃進非指標的 ID")

func From[I any, P Pointer[I]](u uuid.UUID) I {
	var id I
	P(&id).set(u)
	return id
}

func FromPtr[I any, P Pointer[I]](u *uuid.UUID) *I {
	if u == nil {
		return nil
	}
	id := From[I, P](*u)
	return &id
}

func FromSlice[I any, P Pointer[I]](us []uuid.UUID) []I {
	if us == nil {
		return nil
	}
	out := make([]I, len(us))
	for i, u := range us {
		out[i] = From[I, P](u)
	}
	return out
}

func New[I any, P Pointer[I]](generate func() uuid.UUID) I {
	return From[I, P](generate())
}

func Parse[I any, P Pointer[I]](s string) (I, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		var zero I
		return zero, fmt.Errorf("ids：%w", err)
	}
	return From[I, P](u), nil
}

func MustParse[I any, P Pointer[I]](s string) I {
	id, err := Parse[I, P](s)
	if err != nil {
		panic(err)
	}
	return id
}

func UUIDs[I interface{ UUID() uuid.UUID }](in []I) []uuid.UUID {
	if in == nil {
		return nil
	}
	out := make([]uuid.UUID, len(in))
	for i, id := range in {
		out[i] = id.UUID()
	}
	return out
}

func UUIDPtr[I interface{ UUID() uuid.UUID }](in *I) *uuid.UUID {
	if in == nil {
		return nil
	}
	u := (*in).UUID()
	return &u
}

func (id *ID[T]) set(u uuid.UUID) { id.u = u }

func (id ID[T]) UUID() uuid.UUID { return id.u }

func (id ID[T]) String() string { return id.u.String() }

func (id ID[T]) IsZero() bool { return id.u == uuid.Nil() }

func (id ID[T]) Compare(other ID[T]) int { return id.u.Compare(other.u) }

func (id ID[T]) MarshalText() ([]byte, error) { return id.u.MarshalText() }

func (id *ID[T]) UnmarshalText(b []byte) error { return id.u.UnmarshalText(b) }

func (id ID[T]) UUIDValue() (pgtype.UUID, error) {
	return pgtype.UUID{Bytes: id.u, Valid: true}, nil
}

func (id *ID[T]) ScanUUID(v pgtype.UUID) error {
	if !v.Valid {
		return errNull
	}
	id.u = v.Bytes
	return nil
}
