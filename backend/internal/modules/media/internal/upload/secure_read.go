package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/secure"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const rewrapBatch = 100

func assetFromView(a store.GetAssetViewRow) store.MediaAsset {
	return store.MediaAsset{
		ID: a.ID, Visibility: a.Visibility, ObjectKey: a.ObjectKey, ContentType: a.ContentType, SizeBytes: a.SizeBytes,
		State: a.State, KekID: a.KekID, WrappedDek: a.WrappedDek, ChunkCount: a.ChunkCount, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}

func (s *Service) openAsset(ctx context.Context, a store.MediaAsset) (io.ReadCloser, error) {
	if a.KekID == nil || len(a.WrappedDek) == 0 {
		return nil, fmt.Errorf("media：機敏資產 %s 沒有 wrapped DEK", a.ID)
	}
	if a.ChunkCount == nil || *a.ChunkCount <= 0 {
		return nil, fmt.Errorf("media：機敏資產 %s 沒有段總數：%w", a.ID, secure.ErrCorrupt)
	}
	dek, err := s.d.Keyring.Unwrap(a.ID, *a.KekID, a.WrappedDek)
	if err != nil {
		return nil, fmt.Errorf("media：解開資產 %s 的 DEK：%w", a.ID, err)
	}
	rows, err := s.q(ctx).ListSecureChunks(ctx, a.ID)
	if err != nil {
		return nil, fmt.Errorf("media：列出資產 %s 的段：%w", a.ID, err)
	}
	if len(rows) != int(*a.ChunkCount) {
		return nil, fmt.Errorf("media：資產 %s 有 %d 段、應有 %d 段：%w", a.ID, len(rows), *a.ChunkCount, secure.ErrCorrupt)
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		if int(r.Idx) != i {
			return nil, fmt.Errorf("media：資產 %s 的段序號不連續：%w", a.ID, secure.ErrCorrupt)
		}
		keys[i] = r.ObjectKey
	}
	r := &chunkedReader{ctx: ctx, store: s.d.Store, dek: dek, asset: a.ID, keys: keys}
	if err := r.openNext(); err != nil {
		return nil, err
	}
	return r, nil
}

type chunkedReader struct {
	ctx   context.Context
	store storage.Store
	dek   []byte
	asset ids.AssetID
	keys  []string
	next  int
	cur   *secure.Reader
	rc    io.ReadCloser
	err   error
}

func (r *chunkedReader) openNext() error {
	index := r.next
	rc, err := r.store.Get(r.ctx, r.keys[index])
	if err != nil {
		return fmt.Errorf("media：讀取資產 %s 的第 %d 段：%w", r.asset, index, err)
	}
	cur, err := secure.NewChunkReader(rc, r.dek, secure.Chunk{Asset: r.asset, Index: u32(index), Count: u32(len(r.keys))})
	if err != nil {
		_ = rc.Close()
		return fmt.Errorf("media：資產 %s 第 %d 段的密文 header：%w", r.asset, index, err)
	}
	r.cur, r.rc = cur, rc
	r.next++
	return nil
}

func (r *chunkedReader) Read(p []byte) (int, error) {
	for {
		if r.err != nil {
			return 0, r.err
		}
		if r.cur == nil {
			if r.next >= len(r.keys) {
				return 0, io.EOF
			}
			if err := r.openNext(); err != nil {
				r.err = err
				return 0, err
			}
		}
		n, err := r.cur.Read(p)
		if errors.Is(err, io.EOF) {
			_ = r.rc.Close()
			r.cur, r.rc = nil, nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		if err != nil {
			r.err = err
			return n, err
		}
		return n, nil
	}
}

func (r *chunkedReader) Close() error {
	r.err = errClosed
	if r.rc == nil {
		r.cur = nil
		return nil
	}
	err := r.rc.Close()
	r.cur, r.rc = nil, nil
	return err
}

var errClosed = errors.New("media：機敏讀取已關閉")

func (s *Service) ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return nil, "", err
	}
	if s.d.Keyring == nil {
		return nil, "", model.ErrNoKeyring
	}
	a, err := s.q(ctx).GetAssetView(ctx, assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	if err != nil {
		return nil, "", fmt.Errorf("media：讀取資產：%w", err)
	}
	if model.Visibility(a.Visibility) != model.VisibilitySecure {
		return nil, "", model.ErrNotSecure
	}
	if deriveState(a) != model.AssetActive {
		return nil, "", apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	copyReq, err := s.q(ctx).GetCopyRequest(ctx, assetID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", fmt.Errorf("media：讀取資產 %s 的複製請求：%w", assetID, err)
	}
	if err == nil && copyReq.CompletedAt == nil {
		return nil, "", apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	rc, err := s.openAsset(ctx, assetFromView(a))
	if err != nil {
		return nil, "", err
	}
	return rc, a.ContentType, nil
}

func (s *Service) ReadStagedSecure(ctx context.Context, uploader model.Uploader, token string) (io.ReadCloser, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return nil, err
	}
	if s.d.Keyring == nil {
		return nil, model.ErrNoKeyring
	}
	if err := checkUploader(ctx, uploader); err != nil {
		return nil, err
	}
	row, err := s.own(ctx, uploader, token)
	if err != nil {
		return nil, err
	}
	if model.Visibility(row.Visibility) != model.VisibilitySecure {
		return nil, model.ErrNotSecure
	}
	view, err := s.q(ctx).GetUploadView(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("media：讀取暫存上傳：%w", err)
	}
	if model.UploadState(view.State) != model.StateReady || view.Confirmed || !view.ExpiresAt.After(s.d.Now()) || view.AssetID == nil {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.MediaSecurePreviewUnavailable(loc(ctx)))
	}
	a, err := s.q(ctx).GetAssetView(ctx, *view.AssetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ForUser(apperr.KindNotFound, text.MediaAssetNotFound(loc(ctx)))
	}
	if err != nil {
		return nil, fmt.Errorf("media：讀取資產：%w", err)
	}
	return s.openAsset(ctx, assetFromView(a))
}

func (s *Service) RewrapDEKs(ctx context.Context) (int, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return 0, err
	}
	if s.d.Keyring == nil {
		return 0, model.ErrNoKeyring
	}
	primary := s.d.Keyring.PrimaryID()
	uploads, uploadErr := s.rewrapUploads(ctx, primary)
	if s.afterRewrapUploads != nil {
		s.afterRewrapUploads(ctx)
	}
	assets, assetErr := s.rewrapAssets(ctx, primary)
	return uploads + assets, errors.Join(uploadErr, assetErr)
}

func (s *Service) rewrapUploads(ctx context.Context, primary string) (int, error) {
	var errs []error
	total := 0
	after := uuid.UUID{}
	for {
		rows, err := s.q(ctx).ListUploadsToRewrap(ctx, store.ListUploadsToRewrapParams{PrimaryKekID: &primary, AfterID: after, MaxRows: rewrapBatch})
		if err != nil {
			return total, errors.Join(append(errs, fmt.Errorf("media：列出待重新包裹的上傳中暫存：%w", err))...)
		}
		for _, r := range rows {
			n, err := s.rewrapUpload(ctx, r, primary)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			total += n
		}
		if len(rows) < rewrapBatch {
			break
		}
		after = rows[len(rows)-1].ID
	}
	return total, errors.Join(errs...)
}

func (s *Service) rewrapAssets(ctx context.Context, primary string) (int, error) {
	var errs []error
	total := 0
	after := ids.AssetID{}
	for {
		rows, err := s.q(ctx).ListAssetsToRewrap(ctx, store.ListAssetsToRewrapParams{PrimaryKekID: &primary, AfterID: after, MaxRows: rewrapBatch})
		if err != nil {
			return total, errors.Join(append(errs, fmt.Errorf("media：列出待重新包裹的資產：%w", err))...)
		}
		for _, r := range rows {
			n, err := s.rewrapOne(ctx, r, primary)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			total += n
		}
		if len(rows) < rewrapBatch {
			break
		}
		after = rows[len(rows)-1].ID
	}
	return total, errors.Join(errs...)
}

func (s *Service) rewrapUpload(ctx context.Context, r store.ListUploadsToRewrapRow, primary string) (int, error) {
	if r.KekID == nil || r.PlannedAssetID == nil {
		return 0, fmt.Errorf("media：機敏暫存上傳 %s 沒有 kek_id 或預配的資產 ID", r.ID)
	}
	dek, err := s.d.Keyring.Unwrap(*r.PlannedAssetID, *r.KekID, r.WrappedDek)
	if err != nil {
		return 0, fmt.Errorf("media：解開暫存上傳 %s 的 DEK：%w", r.ID, err)
	}
	_, wrapped, err := s.d.Keyring.WrapWith(primary, *r.PlannedAssetID, dek)
	if err != nil {
		return 0, err
	}
	n, err := s.q(ctx).RewrapUpload(ctx, store.RewrapUploadParams{ID: r.ID, OldKekID: r.KekID, NewKekID: &primary, NewWrappedDek: wrapped, Now: s.d.Now()})
	if err != nil {
		return 0, fmt.Errorf("media：更新暫存上傳 %s 的 wrapped DEK：%w", r.ID, err)
	}
	return int(n), nil
}

func (s *Service) rewrapOne(ctx context.Context, r store.ListAssetsToRewrapRow, primary string) (int, error) {
	if r.KekID == nil {
		return 0, fmt.Errorf("media：機敏資產 %s 沒有 kek_id", r.ID)
	}
	dek, err := s.d.Keyring.Unwrap(r.ID, *r.KekID, r.WrappedDek)
	if err != nil {
		return 0, fmt.Errorf("media：解開資產 %s 的 DEK：%w", r.ID, err)
	}
	_, wrapped, err := s.d.Keyring.WrapWith(primary, r.ID, dek)
	if err != nil {
		return 0, err
	}
	n, err := s.q(ctx).RewrapAsset(ctx, store.RewrapAssetParams{
		ID: r.ID, OldKekID: r.KekID, NewKekID: &primary, NewWrappedDek: wrapped, Now: s.d.Now(),
	})
	if err != nil {
		return 0, fmt.Errorf("media：更新資產 %s 的 wrapped DEK：%w", r.ID, err)
	}
	return int(n), nil
}
