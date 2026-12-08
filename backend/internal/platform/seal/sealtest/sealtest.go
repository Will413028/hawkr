package sealtest

import (
	"encoding/base64"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

func MAC(tb testing.TB) *seal.MAC {
	tb.Helper()
	mac, err := seal.ParseMAC("test1:" + base64.StdEncoding.EncodeToString([]byte("test-kyc-hash-hmac-key-000000001")))
	if err != nil {
		tb.Fatal(err)
	}
	return mac
}
