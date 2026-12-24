//go:build integration

package media_test

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestGarbageCollectionDoesNotCountAnUploadAnotherRunReclaimedBeforeTheRerun(t *testing.T) {
	f := setup(t)
	begin(t, f, owner)
	f.clock.Advance(media.UploadTTL + time.Minute)
	testdb.BetweenAttempts(t, f.d, "media.staged_uploads", "40001", func() {
		got, err := f.m.CollectGarbage(t.Context())
		if err != nil || got.Claimed != 1 {
			t.Errorf("concurrent CollectGarbage = %+v, %v", got, err)
		}
	})

	got, err := f.m.CollectGarbage(t.Context())

	if err != nil || got.Claimed != 0 {
		t.Fatalf("CollectGarbage = %+v, %v, want nothing claimed by this run", got, err)
	}
}

func TestCopyThatLosesTheRerunLeavesNoUnreferencedObjects(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	before := len(f.store.Keys())
	testdb.BetweenAttempts(t, f.d, "media.asset_copy_requests", "40001", func() {
		if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
			t.Errorf("concurrent ProcessCopies = %d, %v", n, err)
		}
	})

	if _, err := f.m.ProcessCopies(t.Context()); err != nil {
		t.Fatal(err)
	}

	chunks := count(t, f, `SELECT count(*) FROM media.secure_chunks WHERE asset_id = $1`, copyID)
	if added := len(f.store.Keys()) - before; chunks == 0 || added != chunks {
		t.Fatalf("objects added = %d, chunks referenced = %d", added, chunks)
	}
}
