//go:build integration

package content_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	goimage "image"
	"image/png"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/content"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type failingDelete struct {
	*media.Module
	fail bool
}

func (m *failingDelete) MarkDeleted(ctx context.Context, ids []ids.AssetID) error {
	if m.fail {
		return errors.New("boom")
	}
	return m.Module.MarkDeleted(ctx, ids)
}

type realFixture struct {
	m     *content.Module
	db    *db.DB
	media *failingDelete
}

func setupReal(t *testing.T) *realFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "media", Dir: media.Migrations()}, migrate.Module{Name: "content", Dir: content.Migrations()}))
	jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	f := &realFixture{db: d}
	f.media = &failingDelete{Module: media.New(media.Deps{
		DB: d, Jobs: jc, Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7,
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	})}
	f.m = content.NewForTest(content.Ports{
		DB: d, Social: &fakeSocial{readable: map[uuid.UUID]bool{}}, Products: &fakeProducts{public: map[ids.ProductID]bool{publicProduct: true}}, Media: f.media, NewID: uuid.NewV7,
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	})
	return f
}

func (f *realFixture) stage(t *testing.T) (string, ids.AssetID) {
	t.Helper()
	put, err := f.media.PutPublic(context.Background(), media.Uploader{AdminID: adminID}, bytes.NewReader(pngOf(t)))
	if err != nil {
		t.Fatal(err)
	}
	var id ids.AssetID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", put.Token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return put.Token, id
}

func (f *realFixture) assetState(t *testing.T, id ids.AssetID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

func (f *realFixture) create(t *testing.T) (content.Banner, [2]ids.AssetID) {
	t.Helper()
	pt, pa := f.stage(t)
	qt, qa := f.stage(t)
	in := bannerInput()
	in.PreviewImageToken, in.PopupImageToken = pt, qt
	b, err := f.m.CreateBanner(context.Background(), adminID, in)
	if err != nil {
		t.Fatal(err)
	}
	return b, [2]ids.AssetID{pa, qa}
}

func TestReplacingABannerImageConfirmsTheNewAssetAndMarksTheOldDeleted(t *testing.T) {
	t.Parallel()
	f := setupReal(t)
	b, old := f.create(t)
	for _, id := range old {
		if got := f.assetState(t, id); got != "ACTIVE" {
			t.Fatalf("新增後資產 state=%s，預期 ACTIVE", got)
		}
	}
	token, fresh := f.stage(t)
	in := bannerInput()
	in.PreviewImageToken, in.PopupImageToken = token, ""
	if _, err := f.m.UpdateBanner(context.Background(), content.UpdateBannerInput{AdminID: adminID, ID: b.ID, Version: b.Version, Banner: in}); err != nil {
		t.Fatal(err)
	}
	if got := f.assetState(t, fresh); got != "ACTIVE" {
		t.Fatalf("新資產 state=%s，預期 ACTIVE", got)
	}
	if got := f.assetState(t, old[0]); got != "DELETING" {
		t.Fatalf("被換掉的資產 state=%s，預期 DELETING", got)
	}
	if got := f.assetState(t, old[1]); got != "ACTIVE" {
		t.Fatalf("沿用的資產 state=%s，預期 ACTIVE", got)
	}
}

func TestRolledBackBannerWriteLeavesTheNewAssetStaged(t *testing.T) {
	t.Parallel()
	f := setupReal(t)
	b, old := f.create(t)
	token, fresh := f.stage(t)
	in := bannerInput()
	in.PreviewImageToken, in.PopupImageToken = token, ""
	input := content.UpdateBannerInput{AdminID: adminID, ID: b.ID, Version: b.Version, Banner: in}

	f.media.fail = true
	if _, err := f.m.UpdateBanner(context.Background(), input); err == nil {
		t.Fatal("MarkDeleted 失敗應讓換圖回滾")
	}
	f.media.fail = false
	if got := f.assetState(t, fresh); got != "STAGED" {
		t.Fatalf("回滾後新資產 state=%s，預期 STAGED", got)
	}
	if got := f.assetState(t, old[0]); got != "ACTIVE" {
		t.Fatalf("回滾後舊資產 state=%s，預期 ACTIVE", got)
	}
	if _, err := f.m.UpdateBanner(context.Background(), input); err != nil {
		t.Fatalf("回滾後同一個 token 重送應成功：%v", err)
	}
}

func TestDeletingABannerMarksBothImagesDeleted(t *testing.T) {
	t.Parallel()
	f := setupReal(t)
	b, old := f.create(t)
	if err := f.m.DeleteBanner(context.Background(), b.ID, 0); err != nil {
		t.Fatal(err)
	}
	for _, id := range old {
		if got := f.assetState(t, id); got != "DELETING" {
			t.Fatalf("刪除後資產 state=%s，預期 DELETING", got)
		}
	}
}

func TestBannerRefusesATokenStagedByAnotherUploader(t *testing.T) {
	t.Parallel()
	f := setupReal(t)
	put, err := f.media.PutPublic(context.Background(), media.Uploader{AdminID: idfixture.Admin(9999)}, bytes.NewReader(pngOf(t)))
	if err != nil {
		t.Fatal(err)
	}
	qt, _ := f.stage(t)
	in := bannerInput()
	in.PreviewImageToken, in.PopupImageToken = put.Token, qt
	if _, err := f.m.CreateBanner(context.Background(), adminID, in); err == nil {
		t.Fatal("別人的 token 應被拒絕")
	}
	page, err := f.m.ListBanners(context.Background(), nil, 50)
	if err != nil || len(page.Banners) != 0 {
		t.Fatalf("被拒的建立不得寫入：%v %v", page.Banners, err)
	}
}

func pngOf(t *testing.T) []byte {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}
