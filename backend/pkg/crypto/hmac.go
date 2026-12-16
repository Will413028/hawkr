package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func HMACLookup(secret string, plaintext string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(plaintext))
	return hex.EncodeToString(m.Sum(nil))
}
