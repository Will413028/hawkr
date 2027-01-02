package storage

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Prefix string

const (
	PrefixTmp Prefix = "tmp"

	PrefixPublic Prefix = "public"

	PrefixSecure Prefix = "secure"
)

const PublicCacheControl = "public, max-age=3600"

func CacheControlFor(key string) string {
	if strings.HasPrefix(key, string(PrefixPublic)+"/") {
		return PublicCacheControl
	}
	return ""
}

func NewKey(p Prefix) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	var h [32]byte
	hex.Encode(h[:], b[:])
	return string(p) + "/" + string(h[0:8]) + "-" + string(h[8:12]) + "-" + string(h[12:16]) + "-" + string(h[16:20]) + "-" + string(h[20:32])
}

func SecurePrefix(assetID ids.AssetID) string {
	return string(PrefixSecure) + "/" + assetID.String() + "/"
}

func NewSecureChunkKey(assetID ids.AssetID, index int) string {
	return SecurePrefix(assetID) + strconv.Itoa(index) + "/" + strings.TrimPrefix(NewKey(PrefixSecure), string(PrefixSecure)+"/")
}
