//go:build integration

package buyer_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func setAvatar(t *testing.T, f *fixture, p Profile, token string) (Profile, error) {
	t.Helper()
	return f.module.UpdateProfile(context.Background(), UpdateProfileInput{
		BuyerID:           p.BuyerID,
		ExpectedVersion:   p.Version,
		AvatarStagedToken: &token,
	})
}

func avatarAssetOf(t *testing.T, f *fixture, buyerID ids.BuyerID) *uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	must(t, f.database.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT avatar_asset_id FROM buyer.buyers WHERE buyer_id=$1", buyerID).Scan(&id))
	return id
}

func uploadState(t *testing.T, f *fixture, assetID uuid.UUID) string {
	t.Helper()
	var state string
	must(t, f.database.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT state FROM media.staged_uploads WHERE asset_id=$1", assetID).Scan(&state))
	return state
}

func TestReplacingTheAvatarConfirmsTheNewAssetAndMarksTheOldDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(50))
	firstToken, first := stageAvatar(t, f, p.AccountID)
	cur, err := setAvatar(t, f, p, firstToken)
	must(t, err)
	if got := assetState(t, f, first); got != "ACTIVE" {
		t.Fatalf("第一張頭像 state=%s，預期 ACTIVE", got)
	}
	secondToken, second := stageAvatar(t, f, p.AccountID)
	cur, err = setAvatar(t, f, cur, secondToken)
	must(t, err)
	if got := assetState(t, f, second); got != "ACTIVE" {
		t.Fatalf("新頭像 state=%s，預期 ACTIVE", got)
	}
	if got := assetState(t, f, first); got != "DELETING" {
		t.Fatalf("被換掉的頭像 state=%s，預期 DELETING", got)
	}
	if id := avatarAssetOf(t, f, p.BuyerID); id == nil || *id != second {
		t.Fatalf("avatar_asset_id=%v，預期 %s", id, second)
	}
	if cur.Avatar == nil {
		t.Fatal("avatar object key 為空")
	}
}

func TestFirstAvatarMarksNothingDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(51))
	token, asset := stageAvatar(t, f, p.AccountID)
	_, err := setAvatar(t, f, p, token)
	must(t, err)
	if got := assetState(t, f, asset); got != "ACTIVE" {
		t.Fatalf("state=%s，預期 ACTIVE", got)
	}
	if n := notActiveAssets(t, f); n != 0 {
		t.Fatalf("有 %d 個資產不是 ACTIVE", n)
	}
}

func TestRolledBackAvatarWriteLeavesTheNewAssetStaged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(52))
	firstToken, first := stageAvatar(t, f, p.AccountID)
	cur, err := setAvatar(t, f, p, firstToken)
	must(t, err)
	secondToken, second := stageAvatar(t, f, p.AccountID)

	f.failMarkDeleted.Store(true)
	if _, err := setAvatar(t, f, cur, secondToken); err == nil {
		t.Fatal("MarkDeleted 失敗應讓換圖回滾")
	}
	f.failMarkDeleted.Store(false)

	if got := assetState(t, f, second); got != "STAGED" {
		t.Fatalf("回滾後新資產 state=%s，預期 STAGED", got)
	}
	if got := uploadState(t, f, second); got != "READY" {
		t.Fatalf("回滾後新暫存 state=%s，預期 READY（未確認）", got)
	}
	if got := assetState(t, f, first); got != "ACTIVE" {
		t.Fatalf("回滾後舊資產 state=%s，預期 ACTIVE", got)
	}
	if id := avatarAssetOf(t, f, p.BuyerID); id == nil || *id != first {
		t.Fatalf("回滾後 avatar_asset_id=%v，預期 %s", id, first)
	}
	if _, err := setAvatar(t, f, cur, secondToken); err != nil {
		t.Fatalf("回滾後同一個 token 重送應成功：%v", err)
	}
}

func TestRejectedAvatarWriteDoesNotConfirm(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(53))
	token, asset := stageAvatar(t, f, p.AccountID)
	stale := p
	stale.Version = p.Version + 5
	if _, err := setAvatar(t, f, stale, token); err == nil {
		t.Fatal("版本不符應失敗")
	}
	if got := assetState(t, f, asset); got != "STAGED" {
		t.Fatalf("state=%s，預期 STAGED", got)
	}
}

func TestAvatarTokenOfAnotherAccountIsRefused(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(54))
	other := profile(t, f, idfixture.Account(55))
	token, asset := stageAvatar(t, f, other.AccountID)
	if _, err := setAvatar(t, f, p, token); err == nil {
		t.Fatal("別的帳號的 token 應被拒絕")
	}
	if got := assetState(t, f, asset); got != "STAGED" {
		t.Fatalf("state=%s，預期 STAGED", got)
	}
}

func TestClosingWithdrawsThePublicAvatarAndErasingDeletesTheKeptCopy(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := profile(t, f, idfixture.Account(56))
	token, asset := stageAvatar(t, f, p.AccountID)
	_, err := setAvatar(t, f, p, token)
	must(t, err)
	bare := profile(t, f, idfixture.Account(57))

	for range 2 {
		must(t, f.module.CloseForDeletion(ctx, p.BuyerID))
	}
	must(t, f.module.CloseForDeletion(ctx, bare.BuyerID))
	if got := assetState(t, f, asset); got != "DELETING" {
		t.Fatalf("關閉後公開的頭像要撤下：state=%s", got)
	}
	kept := avatarAssetOf(t, f, p.BuyerID)
	if kept == nil || *kept == asset {
		t.Fatalf("關閉後要留下加密副本：avatar_asset_id=%v", kept)
	}
	if got := assetState(t, f, *kept); got != "ACTIVE" {
		t.Fatalf("副本要留到放行清除：state=%s", got)
	}
	if n := count(t, f, "SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'"); n != 1 {
		t.Fatalf("加密副本=%d，預期 1", n)
	}
	erase(t, f, p)
	erase(t, f, bare)
	if got := assetState(t, f, *kept); got != "DELETING" {
		t.Fatalf("清除後副本 state=%s，預期 DELETING", got)
	}
}

func TestRolledBackEraseKeepsTheAvatarActive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := profile(t, f, idfixture.Account(58))
	token, _ := stageAvatar(t, f, p.AccountID)
	_, err := setAvatar(t, f, p, token)
	must(t, err)
	boom := errors.New("boom")
	must(t, f.module.CloseForDeletion(ctx, p.BuyerID))
	kept := avatarAssetOf(t, f, p.BuyerID)
	if kept == nil {
		t.Fatal("關閉後要留下加密副本")
	}
	release(t, f, p)
	err = f.database.InTx(ctx, func(ctx context.Context) error {
		must(t, f.module.EraseBuyer(ctx, p.BuyerID))
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if got := assetState(t, f, *kept); got != "ACTIVE" {
		t.Fatalf("回滾後 state=%s，預期 ACTIVE", got)
	}
}

func TestSecureAssetCannotBeTheAvatar(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := profile(t, f, idfixture.Account(59))
	data := pngBytes(t)
	put, err := f.media.PutSecure(context.Background(), media.Uploader{AccountID: p.AccountID}, bytes.NewReader(data), int64(len(data)))
	must(t, err)
	_, err = setAvatar(t, f, p, put.Token)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v，預期 InvalidInput", err)
	}
	if n := activeAssets(t, f); n != 0 {
		t.Fatalf("機敏資產被確認：%d", n)
	}
	if id := avatarAssetOf(t, f, p.BuyerID); id != nil {
		t.Fatalf("avatar_asset_id=%v，預期 NULL", id)
	}
}

func activeAssets(t *testing.T, f *fixture) int {
	t.Helper()
	n, err := media.CountAssetsInState(context.Background(), f.database, media.AssetActive)
	must(t, err)
	return n
}

func notActiveAssets(t *testing.T, f *fixture) int {
	t.Helper()
	total := 0
	for _, st := range []media.AssetState{media.AssetStaged, media.AssetDeleting, media.AssetDeleted} {
		n, err := media.CountAssetsInState(context.Background(), f.database, st)
		must(t, err)
		total += n
	}
	return total
}
