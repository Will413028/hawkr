package secure

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const maxKEKIDLen = 255

type Keyring struct {
	ids  []string
	keys map[string][]byte
}

func ParseKeyring(s string) (*Keyring, error) {
	if strings.TrimSpace(s) == "" {
		return nil, errors.New("secure：KEK 設定是空的")
	}
	k := &Keyring{keys: map[string][]byte{}}
	for _, part := range strings.Split(s, ",") {
		id, b64, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok || id == "" || len(id) > maxKEKIDLen {
			return nil, errors.New("secure：KEK 的格式是 id:base64")
		}
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(key) != KeySize {
			return nil, fmt.Errorf("secure：KEK %s 要是標準 base64 的 %d 位元組", id, KeySize)
		}
		if _, dup := k.keys[id]; dup {
			return nil, fmt.Errorf("secure：KEK %s 重複", id)
		}
		k.ids = append(k.ids, id)
		k.keys[id] = key
	}
	return k, nil
}

func (k *Keyring) PrimaryID() string { return k.ids[0] }

func (k *Keyring) IDs() []string { return append([]string(nil), k.ids...) }

func wrapAAD(assetID ids.AssetID, kekID string) []byte {
	u := assetID.UUID()
	return append(u[:], kekID...)
}

func (k *Keyring) Wrap(assetID ids.AssetID, dek []byte) (string, []byte, error) {
	return k.WrapWith(k.PrimaryID(), assetID, dek)
}

func (k *Keyring) WrapWith(kekID string, assetID ids.AssetID, dek []byte) (string, []byte, error) {
	key, ok := k.keys[kekID]
	if !ok {
		return "", nil, fmt.Errorf("secure：找不到 KEK %s", kekID)
	}
	aead, err := newGCM(key)
	if err != nil {
		return "", nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", nil, fmt.Errorf("secure：產生 nonce：%w", err)
	}
	return kekID, aead.Seal(nonce, nonce, dek, wrapAAD(assetID, kekID)), nil
}

func (k *Keyring) Unwrap(assetID ids.AssetID, kekID string, wrapped []byte) ([]byte, error) {
	key, ok := k.keys[kekID]
	if !ok {
		return nil, fmt.Errorf("secure：找不到 KEK %s", kekID)
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(wrapped) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrCorrupt
	}
	nonce, ct := wrapped[:aead.NonceSize()], wrapped[aead.NonceSize():]
	dek, err := aead.Open(nil, nonce, ct, wrapAAD(assetID, kekID))
	if err != nil {
		return nil, ErrCorrupt
	}
	return dek, nil
}

func (Keyring) LogValue() slog.Value { return slog.StringValue("***") }
