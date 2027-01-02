package upload

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/image"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/secure"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB    *db.DB
	Jobs  jobs.Enqueuer
	Store storage.Store

	Process ProcessFunc
	NewID   func() uuid.UUID
	Now     func() time.Time
	Logger  *slog.Logger

	Keyring *secure.Keyring
}

type Service struct {
	d                  Deps
	secureSlots        chan struct{}
	publicSlots        chan struct{}
	afterRewrapUploads func(context.Context)
}

func New(d Deps) *Service {
	if d.DB == nil || d.Jobs == nil || d.Store == nil || d.Process == nil || d.NewID == nil || d.Now == nil {
		panic("media/upload：DB、Jobs、Store、Process、NewID 與 Now 是必要的")
	}
	if model.PresignTTL > model.UploadTTL {
		panic("media/upload：預簽網址的有效期不得超過暫存 TTL")
	}
	required.Deps("upload.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{
		d:           d,
		secureSlots: make(chan struct{}, model.SecureUploadConcurrency),
		publicSlots: make(chan struct{}, model.PublicPutConcurrency),
	}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type BeginInput struct {
	Size        int64
	ContentType string

	MD5 string
}

type BeginResult struct {
	ID        ids.UploadID
	Token     string
	URL       string
	Headers   map[string]string
	ExpiresAt time.Time
}

type Status struct {
	State        model.UploadState
	RejectReason model.RejectReason
	ExpiresAt    time.Time
}

type ConfirmedAsset struct {
	ID ids.AssetID

	ObjectKey   string
	Visibility  model.Visibility
	ContentType string
	SizeBytes   int64
}

const tokenBytes = 32

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func newToken() string {
	var b [tokenBytes]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func wellFormed(token string) bool {
	return len(token) == base64.RawURLEncoding.EncodedLen(tokenBytes) && !strings.ContainsAny(token, "+/=")
}

func normalizeContentType(ct string) (string, bool) {
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return "", false
	}
	if mt == "image/jpg" {
		mt = image.JPEG.ContentType()
	}
	for _, f := range []image.Format{image.JPEG, image.PNG, image.WebP, image.GIF} {
		if f.ContentType() == mt {
			return mt, true
		}
	}
	return "", false
}

func loc(ctx context.Context) uitext.Locale { return uitext.LocaleFrom(ctx) }

func validate(ctx context.Context, in BeginInput) (BeginInput, error) {
	if in.Size <= 0 {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadSizeZero(loc(ctx))).On("size")
	}
	if in.Size > model.MaxPublicUploadSize {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadSizeTooLarge(loc(ctx), text.MediaUploadSizeTooLargeArgs{Max: int(model.MaxPublicUploadSize)})).On("size")
	}
	ct, ok := normalizeContentType(in.ContentType)
	if !ok {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadContentTypeUnsupported(loc(ctx))).On("content_type")
	}
	in.ContentType = ct
	sum, err := base64.StdEncoding.DecodeString(in.MD5)
	if err != nil || len(sum) != 16 {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadMd5Invalid(loc(ctx))).On("md5")
	}
	return in, nil
}

func notFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.MediaUploadNotFound(loc(ctx)))
}

func (s *Service) referenced(ctx context.Context, uploader model.Uploader, token string) (store.MediaStagedUpload, error) {
	row, err := s.own(ctx, uploader, token)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return store.MediaStagedUpload{}, apperr.ForUser(apperr.KindInvalidInput, text.MediaUploadNotFound(loc(ctx))).On("StagedToken")
	}
	return row, err
}

func checkUploader(ctx context.Context, u model.Uploader) error {
	if (!u.AccountID.IsZero()) == (!u.AdminID.IsZero()) || !u.Store.IsZero() && u.AdminID.IsZero() {
		return apperr.ForUser(apperr.KindInvalidInput, text.MediaUploaderInvalid(loc(ctx))).On("uploader")
	}
	return nil
}

func delegatedStore(u model.Uploader) *ids.StoreID {
	if u.Store.IsZero() {
		return nil
	}
	return &u.Store
}

func uploaderAccount(u model.Uploader) *ids.AccountID {
	if u.AccountID.IsZero() {
		return nil
	}
	return &u.AccountID
}

func uploaderAdmin(u model.Uploader) *ids.AdminID {
	if u.AdminID.IsZero() {
		return nil
	}
	return &u.AdminID
}

func accountOf(row store.MediaStagedUpload) ids.AccountID {
	if row.UploaderAccountID == nil {
		return ids.AccountID{}
	}
	return *row.UploaderAccountID
}

func adminOf(row store.MediaStagedUpload) ids.AdminID {
	if row.UploaderAdminID == nil {
		return ids.AdminID{}
	}
	return *row.UploaderAdminID
}

func storeOf(row store.MediaStagedUpload) ids.StoreID {
	if row.DelegatedStoreID == nil {
		return ids.StoreID{}
	}
	return *row.DelegatedStoreID
}

func ownedBy(row store.MediaStagedUpload, u model.Uploader) bool {
	return accountOf(row) == u.AccountID && adminOf(row) == u.AdminID && storeOf(row) == u.Store
}

func (s *Service) own(ctx context.Context, uploader model.Uploader, token string) (store.MediaStagedUpload, error) {
	if !wellFormed(token) {
		return store.MediaStagedUpload{}, notFound(ctx)
	}
	row, err := s.q(ctx).GetUploadByTokenHash(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.MediaStagedUpload{}, notFound(ctx)
	}
	if err != nil {
		return store.MediaStagedUpload{}, fmt.Errorf("media：讀取暫存上傳：%w", err)
	}
	if !ownedBy(row, uploader) {
		return store.MediaStagedUpload{}, notFound(ctx)
	}
	return row, nil
}

func (s *Service) Begin(ctx context.Context, uploader model.Uploader, in BeginInput) (BeginResult, error) {
	if err := model.RequireNoTx(ctx); err != nil {
		return BeginResult{}, err
	}
	if err := checkUploader(ctx, uploader); err != nil {
		return BeginResult{}, err
	}
	in, err := validate(ctx, in)
	if err != nil {
		return BeginResult{}, err
	}
	now := s.d.Now()
	id, token, tmpKey := ids.New[ids.UploadID](s.d.NewID), newToken(), storage.NewKey(storage.PrefixTmp)
	presigned, err := s.d.Store.PresignPut(ctx, storage.PresignPutInput{
		Key: tmpKey, ContentLength: in.Size, ContentType: in.ContentType, ContentMD5: in.MD5, Expires: model.PresignTTL,
	})
	if err != nil {
		return BeginResult{}, fmt.Errorf("media：預簽上傳網址：%w", err)
	}
	expiresAt := now.Add(model.UploadTTL)
	err = s.q(ctx).InsertUpload(ctx, store.InsertUploadParams{
		ID: id, TokenHash: hashToken(token), UploaderAccountID: uploaderAccount(uploader), UploaderAdminID: uploaderAdmin(uploader), DelegatedStoreID: ids.UUIDPtr(delegatedStore(uploader)),
		Visibility: string(model.VisibilityPublic), DeclaredSize: in.Size, DeclaredContentType: in.ContentType, DeclaredMd5: &in.MD5,
		TmpKey: &tmpKey, ExpiresAt: expiresAt, Now: now,
	})
	if err != nil {
		return BeginResult{}, fmt.Errorf("media：建立暫存上傳：%w", err)
	}
	return BeginResult{ID: id, Token: token, URL: presigned.URL, Headers: presigned.Headers, ExpiresAt: expiresAt}, nil
}

func (s *Service) Complete(ctx context.Context, uploader model.Uploader, token string) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		row, err := s.referenced(ctx, uploader, token)
		if err != nil {
			return err
		}
		now := s.d.Now()
		finalKey := storage.NewKey(storage.PrefixPublic)
		n, err := s.q(ctx).MarkUploadUploaded(ctx, store.MarkUploadUploadedParams{ID: row.ID, FinalKey: &finalKey, Now: now})
		if err != nil {
			return fmt.Errorf("media：標記已上傳：%w", err)
		}
		if n == 1 {
			return s.enqueueProcess(ctx, row.ID)
		}
		cur, err := s.q(ctx).GetUpload(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("media：重讀暫存上傳：%w", err)
		}
		if st := model.UploadState(cur.State); st == model.StatePending || st == model.StateDeleting || st == model.StateDeleted {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadExpired(loc(ctx)))
		}
		return nil
	})
}

func (s *Service) Get(ctx context.Context, uploader model.Uploader, token string) (Status, error) {
	row, err := s.referenced(ctx, uploader, token)
	if err != nil {
		return Status{}, err
	}
	view, err := s.q(ctx).GetUploadView(ctx, row.ID)
	if err != nil {
		return Status{}, fmt.Errorf("media：讀取暫存上傳：%w", err)
	}
	st := Status{State: model.UploadState(view.State), ExpiresAt: view.ExpiresAt}
	if view.Confirmed {
		st.State = model.StateConfirmed
	}
	if view.RejectReason != nil {
		st.RejectReason = model.RejectReason(*view.RejectReason)
	}
	return st, nil
}

func (s *Service) Confirm(ctx context.Context, uploader model.Uploader, token string, want model.Visibility) (ConfirmedAsset, error) {
	if err := model.RequireTx(ctx); err != nil {
		return ConfirmedAsset{}, err
	}
	row, err := s.own(ctx, uploader, token)
	if err != nil {
		return ConfirmedAsset{}, err
	}
	if model.Visibility(row.Visibility) != want {
		return ConfirmedAsset{}, visibilityMismatch(ctx, want)
	}
	assetID, err := s.q(ctx).ClaimUpload(ctx, store.ClaimUploadParams{ID: row.ID, Now: s.d.Now()})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ConfirmedAsset{}, fmt.Errorf("media：確認暫存上傳：%w", err)
	}
	if err == nil {
		if assetID == nil {
			return ConfirmedAsset{}, fmt.Errorf("media：READY 的暫存上傳 %s 沒有資產", row.ID)
		}
		return s.assetOf(ctx, *assetID, false)
	}
	claim, err := s.q(ctx).GetClaim(ctx, row.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		cur, err := s.q(ctx).GetUpload(ctx, row.ID)
		if err != nil {
			return ConfirmedAsset{}, fmt.Errorf("media：重讀暫存上傳：%w", err)
		}
		return ConfirmedAsset{}, notConfirmable(ctx, cur, s.d.Now())
	}
	if err != nil {
		return ConfirmedAsset{}, fmt.Errorf("media：讀取認領：%w", err)
	}
	if model.ClaimKind(claim.Kind) == model.ClaimReclaimed {
		return ConfirmedAsset{}, apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadExpired(loc(ctx)))
	}
	if !claim.Here {
		return ConfirmedAsset{}, model.MarkConfirmedElsewhere(apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadAlreadyUsed(loc(ctx))))
	}
	if claim.AssetID == nil {
		return ConfirmedAsset{}, fmt.Errorf("media：暫存上傳 %s 的 CONFIRMED 認領沒有資產", row.ID)
	}
	return s.assetOf(ctx, *claim.AssetID, true)
}

func visibilityMismatch(ctx context.Context, want model.Visibility) error {
	if want == model.VisibilitySecure {
		return apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilitySecureRequired(loc(ctx)))
	}
	return apperr.ForUser(apperr.KindInvalidInput, text.MediaVisibilityPublicRequired(loc(ctx)))
}

func notConfirmable(ctx context.Context, row store.MediaStagedUpload, now time.Time) error {
	switch model.UploadState(row.State) {
	case model.StateRejected:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadRejected(loc(ctx)))
	case model.StateDeleting, model.StateDeleted:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadExpired(loc(ctx)))
	case model.StateReady:
		if !row.ExpiresAt.After(now) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadExpired(loc(ctx)))
		}
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadProcessing(loc(ctx)))
	case model.StatePending, model.StateUploading, model.StateUploaded, model.StateConfirmed:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadNotReady(loc(ctx)))
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, text.MediaUploadNotReady(loc(ctx)))
}

func (s *Service) assetOf(ctx context.Context, assetID ids.AssetID, requireActive bool) (ConfirmedAsset, error) {
	a, err := s.q(ctx).GetAssetView(ctx, assetID)
	if err != nil {
		return ConfirmedAsset{}, fmt.Errorf("media：讀取資產：%w", err)
	}
	if requireActive && deriveState(a) != model.AssetActive {
		return ConfirmedAsset{}, apperr.ForUser(apperr.KindFailedPrecondition, text.MediaAssetUnavailable(loc(ctx)))
	}
	return ConfirmedAsset{ID: a.ID, ObjectKey: a.ObjectKey, Visibility: model.Visibility(a.Visibility), ContentType: a.ContentType, SizeBytes: a.SizeBytes}, nil
}

func deriveState(a store.GetAssetViewRow) model.AssetState {
	return model.DeriveAssetState(model.AssetState(a.State), a.Confirmed, a.DeleteRequested)
}

func (s *Service) AssetState(ctx context.Context, assetID ids.AssetID) (model.AssetState, error) {
	return AssetStateOf(ctx, s.d.DB, assetID)
}

func AssetStateOf(ctx context.Context, d *db.DB, assetID ids.AssetID) (model.AssetState, error) {
	a, err := store.New(d.Conn(ctx)).GetAssetView(ctx, assetID)
	if err != nil {
		return "", err
	}
	return deriveState(a), nil
}

func CountAssetsInState(ctx context.Context, d *db.DB, want model.AssetState) (int, error) {
	ids, err := store.New(d.Conn(ctx)).ListAssetIDs(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		got, err := AssetStateOf(ctx, d, id)
		if err != nil {
			return 0, err
		}
		if got == want {
			n++
		}
	}
	return n, nil
}

func acquire(ctx context.Context, slots chan struct{}, wait bool, busy error) (func(), error) {
	release := func() { <-slots }
	if !wait {
		select {
		case slots <- struct{}{}:
			return release, nil
		default:
			return nil, busy
		}
	}
	select {
	case slots <- struct{}{}:
		return release, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
