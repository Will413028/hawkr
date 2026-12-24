package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Fake struct {
	mu sync.Mutex

	Key func(token string) string

	FailConfirm, FailMarkDeleted, FailReadSecure error

	Staged       map[string]Visibility
	Fingerprints map[uuid.UUID]ImageFingerprint

	confirmed map[uuid.UUID]ConfirmedAsset
	deleted   map[uuid.UUID]bool
	secure    map[uuid.UUID][]byte
	calls     []string
	copies    int
	copied    map[uuid.UUID]bool
}

func NewFake() *Fake {
	return &Fake{confirmed: map[uuid.UUID]ConfirmedAsset{}, deleted: map[uuid.UUID]bool{}, secure: map[uuid.UUID][]byte{}, copied: map[uuid.UUID]bool{}, Fingerprints: map[uuid.UUID]ImageFingerprint{}}
}

func (f *Fake) SetFailConfirm(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.FailConfirm = err
}

func AssetFor(token string) uuid.UUID {
	sum := sha256.Sum256([]byte(token))
	return uuid.UUID(sum[:16])
}

func requireTx(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return ErrNoTransaction
	}
	return nil
}

func (f *Fake) Confirm(ctx context.Context, u Uploader, token string, want Visibility) (ConfirmedAsset, error) {
	if err := requireTx(ctx); err != nil {
		return ConfirmedAsset{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "confirm "+token)
	if f.FailConfirm != nil {
		return ConfirmedAsset{}, f.FailConfirm
	}
	if u.ID <= 0 || strings.TrimSpace(token) == "" || strings.HasPrefix(token, "bad") {
		return ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadExpired(uitext.LocaleFrom(ctx)))
	}
	if vis, ok := f.Staged[token]; ok && vis != want {
		if want == VisibilitySecure {
			return ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilitySecureRequired(uitext.LocaleFrom(ctx)))
		}
		return ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilityPublicRequired(uitext.LocaleFrom(ctx)))
	}
	id := AssetFor(token)
	key := "public/" + token + ".jpg"
	contentType := "image/jpeg"
	if want == VisibilitySecure {
		key, contentType = "secure/"+id.String()+"/", "application/pdf"
	}
	if f.Key != nil {
		key = f.Key(token)
	}
	a := ConfirmedAsset{ID: id, ObjectKey: key, Visibility: want, ContentType: contentType, SizeBytes: 1}
	f.confirmed[id] = a
	return a, nil
}

func (f *Fake) CopyPublic(ctx context.Context, u Uploader, sourceID uuid.UUID) (PutPublicResult, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return PutPublicResult{}, model.ErrInTransaction
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "copy-public "+sourceID.String())
	if f.deleted[sourceID] || u.ID <= 0 {
		return PutPublicResult{}, apperr.DeveloperOnly(apperr.KindNotFound, "media asset not found")
	}
	f.copies++
	token := fmt.Sprintf("copy-%d-%s", f.copies, sourceID)
	if fingerprint, ok := f.Fingerprints[sourceID]; ok {
		f.Fingerprints[AssetFor(token)] = fingerprint
	}
	return PutPublicResult{Token: token, ContentType: "image/jpeg", SizeBytes: 1}, nil
}

func (f *Fake) ImageFingerprints(_ context.Context, _ db.DBTX, assetIDs []uuid.UUID) (map[uuid.UUID]ImageFingerprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[uuid.UUID]ImageFingerprint, len(assetIDs))
	for _, id := range assetIDs {
		if fingerprint, ok := f.Fingerprints[id]; ok && !f.deleted[id] {
			out[id] = fingerprint
		}
	}
	return out, nil
}

func (f *Fake) MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error {
	if err := requireTx(ctx); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "mark-deleted")
	if f.FailMarkDeleted != nil {
		return f.FailMarkDeleted
	}
	for _, id := range assetIDs {
		f.deleted[id] = true
	}
	return nil
}

func (f *Fake) CopyToSecure(ctx context.Context, u Uploader, sourceID uuid.UUID) (uuid.UUID, error) {
	if err := requireTx(ctx); err != nil {
		return uuid.UUID{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "copy-to-secure "+sourceID.String())
	src, known := f.confirmed[sourceID]
	if f.deleted[sourceID] || u.ID <= 0 || (known && src.Visibility != VisibilityPublic) {
		return uuid.UUID{}, apperr.DeveloperOnly(apperr.KindNotFound, "media asset not found")
	}
	id := uuid.New()
	f.confirmed[id] = ConfirmedAsset{ID: id, Visibility: VisibilitySecure, SizeBytes: 1}
	f.copied[id] = true
	if data, ok := f.secure[sourceID]; ok {
		f.secure[id] = bytes.Clone(data)
	}
	return id, nil
}

func (f *Fake) CopyStatus(ctx context.Context, copyID uuid.UUID) (CopyStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.copied[copyID] {
		return "", ErrAssetNotFound
	}
	if f.deleted[copyID] {
		return CopyFailed, nil
	}
	return CopyCompleted, nil
}

func (f *Fake) ReadSecure(ctx context.Context, assetID uuid.UUID) (io.ReadCloser, string, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return nil, "", model.ErrInTransaction
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "read-secure "+assetID.String())
	if f.FailReadSecure != nil {
		return nil, "", f.FailReadSecure
	}
	data, ok := f.secure[assetID]
	if !ok || f.deleted[assetID] {
		return nil, "", apperr.DeveloperOnly(apperr.KindNotFound, "file not found")
	}
	return io.NopCloser(bytes.NewReader(data)), http.DetectContentType(data), nil
}

func (f *Fake) PutSecure(assetID uuid.UUID, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secure[assetID] = slices.Clone(data)
}

func (f *Fake) IsConfirmed(assetID uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.confirmed[assetID]
	return ok
}

func (f *Fake) IsDeleted(assetID uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleted[assetID]
}

func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

type MemoryStore struct {
	ObjectStore
	presigns atomic.Int64
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{ObjectStore: storage.NewFake()} }

func (s *MemoryStore) PresignPut(ctx context.Context, in storage.PresignPutInput) (storage.PresignedPut, error) {
	s.presigns.Add(1)
	return s.ObjectStore.PresignPut(ctx, in)
}

func (s *MemoryStore) Presigns() int { return int(s.presigns.Load()) }
