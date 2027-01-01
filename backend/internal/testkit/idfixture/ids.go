package idfixture

import (
	"encoding/binary"
	"uuid"
)

func Account(n int64) int64 { return n }

func Admin(n int64) uuid.UUID {
	if n == 0 {
		return uuid.Nil()
	}
	var id uuid.UUID
	id[6] = 0x70
	id[8] = 0x80
	binary.BigEndian.PutUint32(id[12:], uint32(n&0xffffffff))
	return id
}

func Store(n int64) int64 { return n }

func Buyer(n int64) int64 { return n }
