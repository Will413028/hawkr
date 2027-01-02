//go:build integration

package evidence_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fakeMedia struct {
	mu      sync.Mutex
	deleted []ids.AssetID
}

func (f *fakeMedia) CopyToSecure(context.Context, media.Uploader, ids.AssetID) (ids.AssetID, error) {
	return ids.New[ids.AssetID](uuid.NewV7), nil
}

func (f *fakeMedia) MarkDeleted(_ context.Context, assetIDs []ids.AssetID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, assetIDs...)
	return nil
}

func testParties() retention.PartyAccounts {
	return partyfixture.Each(func(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(1000)))), nil
	}, func(_ context.Context, id ids.StoreID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(2000)).UUID())), nil
	})
}

var now = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

type world struct {
	t       *testing.T
	d       *db.DB
	media   *fakeMedia
	service *evidence.Service
}

func newWorld(t *testing.T) *world {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
	))
	fake := &fakeMedia{}
	return &world{t: t, d: d, media: fake, service: evidence.New(d, preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }}), fake, testParties(), func() time.Time { return now }, uuid.NewV7)}
}

func (w *world) insert(authorID uuid.UUID, secure ...ids.AssetID) uuid.UUID {
	w.t.Helper()
	id := uuid.NewV7()
	images := ""
	for i, s := range secure {
		if i > 0 {
			images += ","
		}
		images += `{"original_asset_id":"` + uuid.NewV7().String() + `","secure_asset_id":"` + s.String() + `"}`
	}
	content := `{"body":"x","images":[` + images + `]}`
	if _, err := w.d.Pool().Exec(context.Background(), `INSERT INTO im.evidence_snapshots (id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at)
		VALUES ($1, $2, 'CHAT_MESSAGE', $3, '00000000-0000-7000-800c-000000000001', 'BUYER', $4, $5, $6::jsonb, decode(repeat('ab', 32), 'hex'), $5)`, id, uuid.NewV7(), uuid.NewV7(), authorID, now.Add(-time.Hour), content); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *world) held(id uuid.UUID) {
	w.t.Helper()
	if err := w.d.InTx(context.Background(), func(ctx context.Context) error {
		return w.service.HoldEvidenceSnapshot(ctx, id, "REPORT_CASE", uuid.NewV7())
	}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) exists(id uuid.UUID) bool {
	w.t.Helper()
	var n int
	if err := w.d.Pool().QueryRow(context.Background(), `SELECT count(*) FROM im.evidence_snapshots WHERE id = $1`, id).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n == 1
}

func sameSet(got []ids.AssetID, want []ids.AssetID) bool {
	got, want = slices.Clone(got), slices.Clone(want)
	slices.SortFunc(got, ids.AssetID.Compare)
	slices.SortFunc(want, ids.AssetID.Compare)
	return slices.Equal(got, want)
}

func TestCleanupDeletesUnheldSnapshotsAndReleasesTheirCopies(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	keptCopy, goneA, goneB := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	kept := w.insert(idfixture.Buyer(1).UUID(), keptCopy)
	w.held(kept)
	gone := w.insert(idfixture.Buyer(2).UUID(), goneA, goneB, goneA)
	n, err := w.service.Cleanup(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !w.exists(kept) || w.exists(gone) {
		t.Fatalf("held=%v unheld=%v", w.exists(kept), w.exists(gone))
	}
	if !sameSet(w.media.deleted, []ids.AssetID{goneA, goneB}) {
		t.Fatalf("MarkDeleted ids = %v, want only %v and %v once", w.media.deleted, goneA, goneB)
	}
}

func TestPurgeUnheldOfAuthorKeepsOtherAuthorsAndHeldSnapshots(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	mine, theirs, heldMine := w.insert(idfixture.Buyer(7).UUID()), w.insert(idfixture.Buyer(8).UUID()), w.insert(idfixture.Buyer(7).UUID())
	w.held(heldMine)
	n, err := w.service.PurgeUnheldOfAuthor(context.Background(), model.PartyBuyer, idfixture.Buyer(7).UUID())
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if w.exists(mine) || !w.exists(theirs) || !w.exists(heldMine) {
		t.Fatalf("mine=%v theirs=%v heldMine=%v", w.exists(mine), w.exists(theirs), w.exists(heldMine))
	}
}

func TestCleanupKeepsSnapshotsOfAHeldPartyUntilReleased(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		subject preservation.Subject
		owner   preservation.Owner
	}{
		{"author account", preservation.Account(idfixture.Account(1002)), preservation.OwnerIdentity},
		{"store", preservation.Subject{Kind: preservation.SubjectStore, ID: idfixture.Store(1).UUID()}, preservation.OwnerSeller},
		{"store owner account", preservation.Account(idfixture.Account(2001)), preservation.OwnerIdentity},
	} {
		w := newWorld(t)
		ctx := context.Background()
		id := w.insert(idfixture.Buyer(2).UUID())
		registry := preservation.New(preservation.Deps{DB: w.d, Now: time.Now})
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
		if err := w.d.InTx(ctx, func(ctx context.Context) error {
			return registry.PlaceSubject(ctx, tc.subject, holder, preservation.Indefinite())
		}); err != nil {
			t.Fatal(err)
		}
		if n, err := w.service.Cleanup(ctx); err != nil || n != 0 || !w.exists(id) {
			t.Fatalf("%s held: n=%d err=%v", tc.name, n, err)
		}
		if err := w.d.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, tc.owner, holder) }); err != nil {
			t.Fatal(err)
		}
		if n, err := w.service.Cleanup(ctx); err != nil || n != 1 || w.exists(id) {
			t.Fatalf("%s released: n=%d err=%v", tc.name, n, err)
		}
	}
}

func TestFreezeReportRefusesATargetLockedInAnotherTransaction(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	conversationID, messageID := uuid.NewV7(), uuid.NewV7()
	if _, err := w.d.Pool().Exec(ctx, `INSERT INTO im.conversations (id, buyer_id, store_id, last_seq, last_message_at, created_at) VALUES ($1, '00000000-0000-7000-800b-000000000001', '00000000-0000-7000-800c-000000000001', 1, $2, $2)`, conversationID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := w.d.Pool().Exec(ctx, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, request_id, message_type, content, created_at) VALUES ($1, $2, 1, 'BUYER', $3, 'TEXT', 'x', $4)`, messageID, conversationID, uuid.NewV7(), now); err != nil {
		t.Fatal(err)
	}
	reported := model.ReportedMessage{ConversationID: conversationID, BuyerID: idfixture.Buyer(1), StoreID: idfixture.Store(1), Message: model.ReportedChatMessage{ID: messageID, Seq: 1, SenderKind: model.PartyBuyer, SenderID: idfixture.Store(1).UUID(), Type: model.TypeText, Text: "x", CreatedAt: now}}
	var target evidence.Target
	lock := func(ctx context.Context) error {
		locked, err := w.service.LockReportTarget(ctx, messageID)
		if err != nil {
			return err
		}
		target, err = locked.Capturing(reported, idfixture.Account(1001), now)
		return err
	}
	if err := w.d.InTx(ctx, lock); err != nil {
		t.Fatal(err)
	}
	if err := w.d.InTx(ctx, func(ctx context.Context) error {
		_, err := w.service.FreezeReport(ctx, target, ids.New[ids.CaseID](uuid.NewV7))
		return err
	}); err == nil {
		t.Fatal("別的交易鎖定的對象不該能凍結")
	}
	var snapshot evidence.Snapshot
	if err := w.d.InTx(ctx, func(ctx context.Context) error {
		if err := lock(ctx); err != nil {
			return err
		}
		var err error
		snapshot, err = w.service.FreezeReport(ctx, target, ids.New[ids.CaseID](uuid.NewV7))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !w.exists(snapshot.ID) {
		t.Fatal("同一個交易鎖定後要能凍結")
	}
}

func TestCleanupReleasesTheCopiesOfTheReportedMessageAndItsContext(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	before, reported, after := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	image := func(secure ids.AssetID) string {
		return `{"original_asset_id":"` + uuid.NewV7().String() + `","secure_asset_id":"` + secure.String() + `"}`
	}
	content := `{"body":"x","seq":2,"images":[` + image(reported) + `],"context":[{"seq":1,"images":[` + image(before) + `]},{"seq":3,"images":[` + image(after) + `]}]}`
	id := uuid.NewV7()
	if _, err := w.d.Pool().Exec(context.Background(), `INSERT INTO im.evidence_snapshots (id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at)
		VALUES ($1, $2, 'CHAT_MESSAGE', $3, '00000000-0000-7000-800c-000000000001', 'BUYER', '00000000-0000-7000-800b-000000000002', $4, $5::jsonb, decode(repeat('cd', 32), 'hex'), $4)`, id, uuid.NewV7(), uuid.NewV7(), now.Add(-time.Hour), content); err != nil {
		t.Fatal(err)
	}
	if n, err := w.service.Cleanup(context.Background()); err != nil || n != 1 || w.exists(id) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !sameSet(w.media.deleted, []ids.AssetID{before, reported, after}) {
		t.Fatalf("MarkDeleted ids = %v, want the copies of the message and of its context %v", w.media.deleted, []ids.AssetID{before, reported, after})
	}
}
