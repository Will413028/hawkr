package idfixture

import (
	"encoding/binary"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	accountKind = 0x0a
	adminKind   = 0x00
	storeKind   = 0x0c
	buyerKind   = 0x0b
)

func Account(n int64) ids.AccountID { return ids.From[ids.AccountID](numbered(accountKind, n)) }

func Admin(n int64) ids.AdminID { return ids.From[ids.AdminID](numbered(adminKind, n)) }

func Store(n int64) ids.StoreID { return ids.From[ids.StoreID](numbered(storeKind, n)) }

func OffsetAccount(id ids.AccountID, delta int64) ids.AccountID {
	return ids.From[ids.AccountID](Offset(id.UUID(), delta))
}

func OffsetStore(id ids.StoreID, delta int64) ids.StoreID {
	return ids.From[ids.StoreID](Offset(id.UUID(), delta))
}

func Buyer(n int64) ids.BuyerID { return ids.From[ids.BuyerID](numbered(buyerKind, n)) }

func numbered(kind byte, n int64) uuid.UUID {
	if n == 0 {
		return uuid.Nil()
	}
	var id uuid.UUID
	id[6] = 0x70
	id[8] = 0x80
	id[9] = kind
	binary.BigEndian.PutUint32(id[12:], uint32(n&0xffffffff))
	return id
}

func Number(id uuid.UUID) int64 { return int64(binary.BigEndian.Uint32(id[12:])) }

func Offset(id uuid.UUID, delta int64) uuid.UUID {
	binary.BigEndian.PutUint32(id[12:], uint32((Number(id)+delta)&0xffffffff))
	return id
}

func OffsetBuyer(id ids.BuyerID, delta int64) ids.BuyerID {
	return ids.From[ids.BuyerID](Offset(id.UUID(), delta))
}
