package mediatest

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

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Fake struct {
	mu sync.Mutex

	Key func(token string) string

	FailConfirm, FailMarkDeleted, FailReadSecure error

	Staged       map[string]media.Visibility
	Fingerprints map[ids.AssetID]media.ImageFingerprint

	confirmed map[ids.AssetID]media.ConfirmedAsset
	deleted   map[ids.AssetID]bool
	secure    map[ids.AssetID][]byte
	calls     []string
	copies    int
	copied    map[ids.AssetID]bool
}

func NewFake() *Fake {
	return &Fake{confirmed: map[ids.AssetID]media.ConfirmedAsset{}, deleted: map[ids.AssetID]bool{}, secure: map[ids.AssetID][]byte{}, copied: map[ids.AssetID]bool{}, Fingerprints: map[ids.AssetID]media.ImageFingerprint{}}
}

func (f *Fake) SetFailConfirm(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.FailConfirm = err
}

func AssetFor(token string) ids.AssetID {
	sum := sha256.Sum256([]byte(token))
	return ids.New[ids.AssetID](func() uuid.UUID { return uuid.UUID(sum[:16]) })
}

func identified(u media.Uploader) bool {
	return !u.AccountID.IsZero() || !u.AdminID.IsZero()
}

func requireTx(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return media.ErrNoTransaction
	}
	return nil
}

func (f *Fake) Confirm(ctx context.Context, u media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error) {
	if err := requireTx(ctx); err != nil {
		return media.ConfirmedAsset{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "confirm "+token)
	if f.FailConfirm != nil {
		return media.ConfirmedAsset{}, f.FailConfirm
	}
	if !identified(u) || strings.TrimSpace(token) == "" || strings.HasPrefix(token, "bad") {
		return media.ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadExpired(uitext.LocaleFrom(ctx)))
	}
	if vis, ok := f.Staged[token]; ok && vis != want {
		if want == media.VisibilitySecure {
			return media.ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilitySecureRequired(uitext.LocaleFrom(ctx)))
		}
		return media.ConfirmedAsset{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilityPublicRequired(uitext.LocaleFrom(ctx)))
	}
	id := AssetFor(token)
	key := "public/" + token + ".jpg"
	contentType := "image/jpeg"
	if want == media.VisibilitySecure {
		key, contentType = "secure/"+id.String()+"/", "application/pdf"
	}
	if f.Key != nil {
		key = f.Key(token)
	}
	a := media.ConfirmedAsset{ID: id, ObjectKey: key, Visibility: want, ContentType: contentType, SizeBytes: 1}
	f.confirmed[id] = a
	return a, nil
}

func (f *Fake) CopyPublic(ctx context.Context, u media.Uploader, sourceID ids.AssetID) (media.PutPublicResult, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return media.PutPublicResult{}, media.ErrInTransaction
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "copy-public "+sourceID.String())
	if f.deleted[sourceID] || !identified(u) {
		return media.PutPublicResult{}, apperr.DeveloperOnly(apperr.KindNotFound, "media asset not found")
	}
	f.copies++
	token := fmt.Sprintf("copy-%d-%s", f.copies, sourceID)
	if fingerprint, ok := f.Fingerprints[sourceID]; ok {
		f.Fingerprints[AssetFor(token)] = fingerprint
	}
	return media.PutPublicResult{Token: token, ContentType: "image/jpeg", SizeBytes: 1}, nil
}

func (f *Fake) ImageFingerprints(_ context.Context, _ db.DBTX, assetIDs []ids.AssetID) (map[ids.AssetID]media.ImageFingerprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[ids.AssetID]media.ImageFingerprint, len(assetIDs))
	for _, id := range assetIDs {
		if fingerprint, ok := f.Fingerprints[id]; ok && !f.deleted[id] {
			out[id] = fingerprint
		}
	}
	return out, nil
}

func (f *Fake) MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error {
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

func (f *Fake) CopyToSecure(ctx context.Context, u media.Uploader, sourceID ids.AssetID) (ids.AssetID, error) {
	if err := requireTx(ctx); err != nil {
		return ids.AssetID{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "copy-to-secure "+sourceID.String())
	src, known := f.confirmed[sourceID]
	if f.deleted[sourceID] || !identified(u) || (known && src.Visibility != media.VisibilityPublic) {
		return ids.AssetID{}, apperr.DeveloperOnly(apperr.KindNotFound, "media asset not found")
	}
	id := ids.New[ids.AssetID](uuid.New)
	f.confirmed[id] = media.ConfirmedAsset{ID: id, Visibility: media.VisibilitySecure, SizeBytes: 1}
	f.copied[id] = true
	if data, ok := f.secure[sourceID]; ok {
		f.secure[id] = bytes.Clone(data)
	}
	return id, nil
}

func (f *Fake) CopyStatus(ctx context.Context, copyID ids.AssetID) (media.CopyStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.copied[copyID] {
		return "", media.ErrAssetNotFound
	}
	if f.deleted[copyID] {
		return media.CopyFailed, nil
	}
	return media.CopyCompleted, nil
}

func (f *Fake) ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return nil, "", media.ErrInTransaction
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

func (f *Fake) PutSecure(assetID ids.AssetID, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secure[assetID] = slices.Clone(data)
}

func (f *Fake) IsConfirmed(assetID ids.AssetID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.confirmed[assetID]
	return ok
}

func (f *Fake) IsDeleted(assetID ids.AssetID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.deleted[assetID]
}

func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}
