//go:build integration

package media_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func inFakeTx(f *fixture, fn func(ctx context.Context) error) error {
	return f.d.InTx(f.t.Context(), fn)
}

func fakeSecureAsset(t *testing.T, f *fixture, fake *mediatest.Fake, token string) ids.AssetID {
	t.Helper()
	var a media.ConfirmedAsset
	err := inFakeTx(f, func(ctx context.Context) error {
		var err error
		a, err = fake.Confirm(ctx, owner, token, media.VisibilitySecure)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

func TestFakeCopyToSecureRefusesNonPublicSourcesAndReportsStatus(t *testing.T) {
	f := setup(t)
	fake := mediatest.NewFake()
	secure := fakeSecureAsset(t, f, fake, "s1")
	err := inFakeTx(f, func(ctx context.Context) error {
		_, err := fake.CopyToSecure(ctx, owner, secure)
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("機敏來源 = %v，預期 NotFound", err)
	}
	var public media.ConfirmedAsset
	var copyID ids.AssetID
	if err := inFakeTx(f, func(ctx context.Context) error {
		var err error
		if public, err = fake.Confirm(ctx, owner, "p1", media.VisibilityPublic); err != nil {
			return err
		}
		copyID, err = fake.CopyToSecure(ctx, owner, public.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := fake.CopyStatus(t.Context(), copyID); err != nil || got != media.CopyCompleted {
		t.Fatalf("CopyStatus = %q, %v", got, err)
	}
	if _, err := fake.CopyStatus(t.Context(), ids.New[ids.AssetID](uuid.New)); !errors.Is(err, media.ErrAssetNotFound) {
		t.Fatalf("未知副本 CopyStatus = %v", err)
	}
}
