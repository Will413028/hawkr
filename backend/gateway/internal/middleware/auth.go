package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"

	"github.com/redis/go-redis/v9"
)

const (
	headerAccountID   = "X-Account-Id"
	headerAccountType = "X-Account-Type"
)

var rdbHolder atomic.Pointer[redis.Client]

func SetRedisClient(r *redis.Client) { rdbHolder.Store(r) }

func GuardRedisClient() *redis.Client { return rdbHolder.Load() }

type identity struct {
	AccountID   int64
	AccountType int32
}

func identityFromHeaders(h http.Header) (*identity, error) {
	rawID, rawType := h.Get(headerAccountID), h.Get(headerAccountType)
	accountID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || accountID <= 0 {
		return nil, fmt.Errorf("%s %q 不是正整數", headerAccountID, rawID)
	}
	accountType, err := strconv.ParseInt(rawType, 10, 32)
	if err != nil || !validAccountType(int32(accountType)) {
		return nil, fmt.Errorf("%s %q 不是合法的角色 bitmask", headerAccountType, rawType)
	}
	return &identity{AccountID: accountID, AccountType: int32(accountType)}, nil
}

func validAccountType(t int32) bool {
	return (t >= 0 && t <= AccountTypeSellerAndBuyer) || t == AccountTypeAdmin
}
