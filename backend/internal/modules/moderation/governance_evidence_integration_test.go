//go:build integration

package moderation

import (
	"bytes"
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) reportWithEvidence(t *testing.T, storeID, ownerAccountID int64, names ...string) StoreReport {
	t.Helper()
	f.everExposed(t, storeID)
	reporter := ownerAccountID + 1000
	r, err := f.module.SubmitStoreReport(context.Background(), SubmitReportInput{
		StoreID: storeID, ReporterBuyerID: 5, AccountID: reporter, Category: policy.FoodSafety,
		Description: "附圖", EvidenceTokens: f.evidence(t, media.Uploader{ID: reporter}, names...),
	})
	must(t, err)
	return *r.Report
}

func (f *fixture) appealable(t *testing.T) (int64, seller.Store, Measure) {
	t.Helper()
	accountID, s := f.open(t)
	ends := f.now.Add(30 * 24 * time.Hour)
	return accountID, s, f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
}

func (f *fixture) appeal(t *testing.T, accountID int64, m Measure, reason string, names ...string) Measure {
	t.Helper()
	got, err := f.module.SubmitAppeal(context.Background(), SubmitAppealInput{
		AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: reason, EvidenceTokens: f.evidence(t, media.Uploader{ID: accountID}, names...),
	})
	must(t, err)
	return got
}

func TestEvidenceMustBeSecureAssets(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.appealable(t)
	f.everExposed(t, s.StoreID)
	reportToken, reportAsset := f.stagePublic(t, media.Uploader{ID: accountID + 1000})
	appealToken, appealAsset := f.stagePublic(t, media.Uploader{ID: accountID})
	_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{
		StoreID: s.StoreID, ReporterBuyerID: 5, AccountID: accountID + 1000, Category: policy.Fraud, Description: "附圖",
		EvidenceTokens: []string{reportToken},
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) == 0 || ae.FieldViolations()[0].Field != "EvidenceTokens[0]" {
		t.Fatalf("report：%v", err)
	}
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "已改善", EvidenceTokens: []string{appealToken}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("appeal：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.store_reports"); n != 0 {
		t.Fatalf("被拒絕的通報不能留下：%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests"); n != 0 {
		t.Fatalf("被拒絕的申訴不能留下：%d", n)
	}
	f.wantAsset(t, reportAsset, "STAGED")
	f.wantAsset(t, appealAsset, "STAGED")
	secure, secureAsset := f.stageSecure(t, media.Uploader{ID: accountID}, evidencePDF("p2"))
	if _, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: m.SellerVersion(), Reason: "已改善", EvidenceTokens: []string{secure}}); err != nil {
		t.Fatalf("機敏的佐證可以送：%v", err)
	}
	f.wantAsset(t, secureAsset, "ACTIVE")
}

func TestEvidenceReadIsRecordedBeforeTheBytesAreRead(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.appealable(t)
	report := f.reportWithEvidence(t, s.StoreID, accountID, "r0", "r1")
	f.appeal(t, accountID, m, "已改善", "a0")
	appealed := f.measureOf(t, m.ID)
	request := appealed.Appeal().ID

	for name, in := range map[string]ReadEvidenceInput{
		"位置沒有佐證":     {AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: 2},
		"負的位置":       {AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: -1},
		"位置超出上限":     {AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: 5},
		"不存在的通報":     {AdminID: 9, Kind: EvidenceReport, RefID: uuid.NewV7(), Position: 0},
		"以請求 ID 讀通報": {AdminID: 9, Kind: EvidenceReport, RefID: request, Position: 0},
		"以措施 ID 讀申訴": {AdminID: 9, Kind: EvidenceRequest, RefID: m.ID, Position: 0},
		"以通報 ID 讀申訴": {AdminID: 9, Kind: EvidenceRequest, RefID: report.ID, Position: 0},
		"不認得的種類":     {AdminID: 9, Kind: "OTHER", RefID: report.ID, Position: 0},
	} {
		if _, err := f.module.ReadEvidence(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses") != 0 || f.readSecureCalls() != 0 {
		t.Fatal("找不到的佐證不能留下紀錄或問 media")
	}

	got, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: 1})
	must(t, err)
	if !bytes.Equal(fileData(t, got), evidencePDF("r1")) || got.ContentType != "application/pdf" {
		t.Fatalf("report evidence type=%s", got.ContentType)
	}
	got, err = f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: 11, Kind: EvidenceRequest, RefID: request, Position: 0})
	must(t, err)
	if !bytes.Equal(fileData(t, got), evidencePDF("a0")) || got.ContentType != "application/pdf" {
		t.Fatalf("appeal evidence type=%s", got.ContentType)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses WHERE report_id = $1 AND request_id IS NULL AND position = 1 AND admin_id = 9 AND accessed_at = $2",
		report.ID, f.now); n != 1 {
		t.Fatalf("report access rows=%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses WHERE request_id = $1 AND report_id IS NULL AND position = 0 AND admin_id = 11", request); n != 1 {
		t.Fatalf("appeal access rows=%d", n)
	}

	_, err = f.db.Conn(ctx).Exec(ctx, "ALTER TABLE moderation.evidence_accesses ADD CONSTRAINT test_no_writes CHECK (false) NOT VALID")
	must(t, err)
	calls := f.readSecureCalls()
	got, err = f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: 0})
	if err == nil || got.Body != nil || f.readSecureCalls() != calls {
		t.Fatalf("紀錄寫不進去就不能讀：err=%v", err)
	}
	_, err = f.db.Conn(ctx).Exec(ctx, "ALTER TABLE moderation.evidence_accesses DROP CONSTRAINT test_no_writes")
	must(t, err)

	f.probe.SetFailRead(errors.New("media down"))
	if _, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: 9, Kind: EvidenceReport, RefID: report.ID, Position: 0}); err == nil {
		t.Fatal("media 失敗要回錯誤")
	}
	f.probe.SetFailRead(nil)
	if n := f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses"); n != 3 {
		t.Fatalf("accesses=%d", n)
	}
}

func TestEvidenceReadFailuresAreDistinguished(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	f.everExposed(t, s.StoreID)
	r, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{
		StoreID: s.StoreID, ReporterBuyerID: 5, AccountID: accountID + 1000, Category: policy.Fraud, Description: "附圖",
		EvidenceTokens: f.evidence(t, media.Uploader{ID: accountID + 1000}, "x0"),
	})
	must(t, err)
	read := func() error {
		_, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: 9, Kind: EvidenceReport, RefID: r.ReportID, Position: 0})
		return err
	}
	if err := read(); err != nil {
		t.Fatalf("正常讀取：%v", err)
	}
	var evidenceAsset uuid.UUID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT asset_id FROM moderation.report_evidence WHERE report_id = $1", r.ReportID).Scan(&evidenceAsset))
	f.markAssetDeleted(t, ctx, evidenceAsset)
	if err := read(); !errors.Is(err, seller.ErrFileMissing) {
		t.Fatalf("media 說沒有：%v", err)
	}
	f.probe.SetFailRead(media.ErrNotSecure)
	if err := read(); !errors.Is(err, media.ErrNotSecure) || errors.Is(err, seller.ErrFileMissing) || apperr.KindOf(err) == apperr.KindNotFound {
		t.Fatalf("不是機敏資產：%v", err)
	}
	f.probe.SetFailRead(nil)
	if n := f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses"); n != 3 {
		t.Fatalf("三次嘗試都要有紀錄：%d", n)
	}
}

func TestMeasureRevisionsRecordEachSellerVisibleVersion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	if v.CurrentRevision != 1 {
		t.Fatalf("current revision=%d", v.CurrentRevision)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = $1 AND revision = 1 AND admin_id = 7 AND created_at = $2
		AND statement_to_seller = $3 AND ends_at = $4`, v.ID, f.now, v.StatementToSeller, ends); n != 1 {
		t.Fatalf("第 1 版：%d", n)
	}
	longer := f.now.Add(72 * time.Hour)
	if _, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 0, ExpectedVersion: v.Version, ChangeEndsAt: true, EndsAt: &longer}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("沒有管理員：%v", err)
	}
	if _, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 8, ExpectedVersion: v.Version + 1, ChangeEndsAt: true, EndsAt: &longer}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale：%v", err)
	}
	f.now = f.now.Add(time.Hour)
	updated, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 8, ExpectedVersion: v.Version, ChangeEndsAt: true, EndsAt: &longer})
	must(t, err)
	if updated.Version != v.Version+1 || updated.CurrentRevision != 2 {
		t.Fatalf("updated version=%d revision=%d", updated.Version, updated.CurrentRevision)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = $1 AND revision = 2 AND admin_id = 8 AND created_at = $2
		AND statement_to_seller = $3 AND ends_at = $4`, v.ID, f.now, v.StatementToSeller, longer); n != 1 {
		t.Fatalf("結束時間的版本：%d", n)
	}
	statement := "新的理由"
	f.now = f.now.Add(time.Hour)
	again, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 9, ExpectedVersion: updated.Version, StatementToSeller: &statement})
	must(t, err)
	if again.CurrentRevision != 3 {
		t.Fatalf("revision=%d", again.CurrentRevision)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = $1 AND revision = 3 AND admin_id = 9
		AND statement_to_seller = $2 AND ends_at = $3`, v.ID, statement, longer); n != 1 {
		t.Fatalf("理由的版本（結束時間沿用目前的）：%d", n)
	}
	same, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 9, ExpectedVersion: again.Version, StatementToSeller: &statement})
	must(t, err)
	if same.Version != again.Version || same.CurrentRevision != 3 {
		t.Fatalf("沒有改變不能產生版本：%+v", same)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = $1", v.ID); n != 3 {
		t.Fatalf("版本數：%d", n)
	}
	got := f.measureOf(t, v.ID)
	if len(got.Revisions) != 3 || got.Revisions[0].StatementToSeller != v.StatementToSeller || got.Revisions[2].StatementToSeller != statement ||
		!got.Revisions[0].EndsAt.Equal(ends) || !got.Revisions[1].EndsAt.Equal(longer) || got.Revisions[1].Author.AdminID == nil || *got.Revisions[1].Author.AdminID != 8 {
		t.Fatalf("revisions=%+v", got.Revisions)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE id = $1 AND statement_to_seller = $2 AND ends_at = $3 AND current_revision = 3", v.ID, statement, longer); n != 1 {
		t.Fatalf("measures 存的是目前值（第 3 版的理由與結束時間）：%d", n)
	}
	warning := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_revisions WHERE measure_id = $1 AND ends_at IS NULL", warning.ID); n != 1 {
		t.Fatalf("警告的版本沒有結束時間：%d", n)
	}
	f.assertCurrentValuesMatchHistory(t)
	for name, sql := range map[string]string{
		"第 0 版":    "INSERT INTO moderation.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ($1, 0, 'x', 1, now())",
		"空的理由":     "INSERT INTO moderation.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ($1, 9, '', 1, now())",
		"重複的版本":    "INSERT INTO moderation.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ($1, 1, 'x', 1, now())",
		"目前的版本不存在": "UPDATE moderation.measures SET current_revision = 9 WHERE id = $1",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql, v.ID); err == nil {
			t.Fatalf("%s 應該被資料庫拒絕", name)
		}
	}
}

func TestAppealRecordsTheRevisionItWasSubmittedAgainst(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, v := f.appealable(t)
	statement := "第二版的理由"
	f.now = f.now.Add(time.Hour)
	second, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 8, ExpectedVersion: v.Version, StatementToSeller: &statement})
	must(t, err)
	appealed := f.appeal(t, accountID, second, "誤判")
	if appealed.Appeal().Revision != 2 || appealed.CurrentRevision != 2 {
		t.Fatalf("appeal revision=%d current=%d", appealed.Appeal().Revision, appealed.CurrentRevision)
	}
	shorter := appealed.EndsAt.Add(-time.Hour)
	admin := f.measureOf(t, v.ID)
	third, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{MeasureID: v.ID, AdminID: 8, ExpectedVersion: admin.Version, ChangeEndsAt: true, EndsAt: &shorter})
	must(t, err)
	if third.CurrentRevision != 3 || third.Appeal().Revision != 2 {
		t.Fatalf("申訴之後的修改不能改申訴的版本：current=%d appeal=%d", third.CurrentRevision, third.Appeal().Revision)
	}
	got := f.measureOf(t, v.ID)
	if got.Appeal().Revision != 2 || got.CurrentRevision != 3 || got.Revisions[got.Appeal().Revision-1].StatementToSeller != statement {
		t.Fatalf("got=%+v", got)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE moderation.measure_requests SET revision = 9 WHERE measure_id = $1", v.ID); err == nil {
		t.Fatal("申訴的版本必須是措施真的有的那一版")
	}
	account, err := f.module.AccountMeasure(ctx, accountID, v.ID)
	must(t, err)
	if len(account.Revisions) != 0 {
		t.Fatalf("賣家讀到的措施不載入版本：%+v", account)
	}
}

func TestMeasureNotesAreAppendOnlyAndDoNotBumpAnyVersion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	ends := f.now.Add(24 * time.Hour)
	blank := f.warningFrom(s.StoreID)
	blank.Note = "  "
	if _, err := f.module.CreateMeasure(ctx, blank); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("第一則註記必填：%v", err)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.violations") + f.countRows(t, "SELECT count(*) FROM moderation.measures") + f.countRows(t, "SELECT count(*) FROM moderation.governance_notes"); n != 0 {
		t.Fatalf("被拒絕的建立不能寫入：%d", n)
	}
	v := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	notes := func() []GovernanceNote {
		t.Helper()
		var all []GovernanceNote
		var after *NoteCursor
		for {
			page, err := f.module.MeasureNotes(ctx, MeasureNoteListInput{MeasureID: v.ID, PageSize: 2, After: after})
			must(t, err)
			all = append(all, page.Items...)
			if page.Next == nil {
				return all
			}
			after = page.Next
		}
	}
	if first := notes(); len(first) != 1 || first[0].Body != "內部紀錄" || first[0].AdminID != 7 || !first[0].CreatedAt.Equal(f.now) {
		t.Fatalf("第一則註記：%+v", first)
	}
	f.now = f.now.Add(time.Hour)
	note, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: v.ID, AdminID: 9, Body: "  補充調查  "})
	must(t, err)
	if note.Body != "補充調查" || note.AdminID != 9 || !note.CreatedAt.Equal(f.now) {
		t.Fatalf("note=%+v", note)
	}
	for _, in := range []CreateMeasureNoteInput{
		{MeasureID: v.ID, AdminID: 9, Body: " "},
		{MeasureID: v.ID, AdminID: 0, Body: "x"},
		{MeasureID: v.ID, AdminID: 9, Body: strings.Repeat("字", 2001)},
	} {
		if _, err := f.module.CreateMeasureNote(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%+v：%v", in, err)
		}
	}
	if _, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: uuid.NewV7(), AdminID: 9, Body: "x"}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的措施：%v", err)
	}
	if _, err := f.module.MeasureNotes(ctx, MeasureNoteListInput{MeasureID: uuid.NewV7()}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的措施：%v", err)
	}
	after := f.measureOf(t, v.ID)
	if got := notes(); after.Version != v.Version || after.CurrentRevision != v.CurrentRevision || !after.UpdatedAt.Equal(v.UpdatedAt) || len(got) != 2 || got[0].Body != "內部紀錄" || got[1].ID != note.ID {
		t.Fatalf("寫註記不能改 version、current_revision 與 updated_at，舊到新：version %d → %d notes=%+v", v.Version, after.Version, got)
	}
	appealed := f.appeal(t, accountID, v, "誤判")
	adminView := f.measureOf(t, v.ID)
	if adminView.Version != v.Version+1 || appealed.Version != v.Version+1 {
		t.Fatalf("appealed.Version=%d", appealed.Version)
	}
	decided, err := f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: v.ID, AdminID: 7, ExpectedVersion: adminView.Version, Outcome: RequestAccepted, Reason: "接受"})
	must(t, err)
	if _, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: v.ID, AdminID: 9, Body: "已撤銷之後的說明"}); err != nil {
		t.Fatal(err)
	}
	if final := f.measureOf(t, v.ID); final.Version != decided.Version || len(notes()) != 3 {
		t.Fatalf("final=%+v notes=%d", final, len(notes()))
	}
	if n := f.countRows(t, "SELECT count(DISTINCT note_id) FROM moderation.governance_notes WHERE measure_id = $1", v.ID); n != 3 {
		t.Fatalf("notes=%d", n)
	}
}

func TestEvidenceAccessesRequireAnOwnerAndExistingEvidence(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, v := f.appealable(t)
	f.appeal(t, accountID, v, "誤判")
	request := f.measureOf(t, v.ID).Appeal().ID
	if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.evidence_accesses (access_id, report_id, request_id, position, admin_id, accessed_at) VALUES (uuidv7(), NULL, NULL, 0, 1, now())"); err == nil {
		t.Fatal("讀取紀錄必須屬於一筆通報或一筆請求")
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO moderation.evidence_accesses (access_id, request_id, position, admin_id, accessed_at) VALUES (uuidv7(), $1, 0, 1, now())", request); err == nil {
		t.Fatal("讀取紀錄必須指向存在的佐證")
	}
}

func TestOnlyStoresThatWereEverPublicCanBeReported(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	submit := func(storeID int64) error {
		_, err := f.module.SubmitStoreReport(ctx, SubmitReportInput{StoreID: storeID, ReporterBuyerID: 7, Category: policy.FoodSafety, Description: "x"})
		return err
	}
	never, missing := submit(s.StoreID), submit(s.StoreID+1000)
	var a, b *apperr.Error
	if !errors.As(never, &a) || !errors.As(missing, &b) || a.Kind() != apperr.KindNotFound || a.DeveloperMessage() != b.DeveloperMessage() || errsentence.Of(a) != errsentence.Of(b) {
		t.Fatalf("從沒公開過的店要與不存在的店相同：%v / %v", never, missing)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.store_reports"); n != 0 {
		t.Fatalf("reports=%d", n)
	}
	f.everExposed(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if err := submit(s.StoreID); err != nil {
		t.Fatalf("曾經公開過、已關閉的店可以通報：%v", err)
	}
}

func TestMeasureCreateAndNoteResponsesEqualTheStoredRows(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, s := f.open(t)
	f.now = f.now.Add(123456789 * time.Nanosecond)
	ends := f.now.Add(24 * time.Hour)
	created := f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	read := f.measureOf(t, created.ID)
	if len(created.Revisions) != 1 || len(read.Revisions) != 1 {
		t.Fatalf("revisions created=%+v read=%+v", created.Revisions, read.Revisions)
	}
	cr, rr := created.Revisions[0], read.Revisions[0]
	if cr.Revision != rr.Revision || cr.StatementToSeller != rr.StatementToSeller || !sameAdmin(cr.Author.AdminID, rr.Author.AdminID) ||
		!cr.CreatedAt.Equal(rr.CreatedAt) || (cr.EndsAt == nil) != (rr.EndsAt == nil) || (cr.EndsAt != nil && !cr.EndsAt.Equal(*rr.EndsAt)) {
		t.Fatalf("建立的第 1 版與之後讀到的不同：\n created %+v\n read    %+v", cr, rr)
	}
	if !created.CreatedAt.Equal(read.CreatedAt) || !created.UpdatedAt.Equal(read.UpdatedAt) || !created.EndsAt.Equal(*read.EndsAt) {
		t.Fatalf("建立時間：created %v/%v read %v/%v", created.CreatedAt, created.UpdatedAt, read.CreatedAt, read.UpdatedAt)
	}
	f.now = f.now.Add(time.Hour + 987654321*time.Nanosecond)
	note, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: created.ID, AdminID: 9, Body: "補充"})
	must(t, err)
	page, err := f.module.MeasureNotes(ctx, MeasureNoteListInput{MeasureID: created.ID, PageSize: 10})
	must(t, err)
	if len(page.Items) != 2 {
		t.Fatalf("notes=%+v", page.Items)
	}
	got := page.Items[1]
	if got.ID != note.ID || got.AdminID != note.AdminID || got.Body != note.Body || !got.CreatedAt.Equal(note.CreatedAt) {
		t.Fatalf("註記回應與之後讀到的不同：\n created %+v\n read    %+v", note, got)
	}
}

func sameAdmin(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
