package measure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/ledger"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	violationField   = "Violation"
	terminationField = "Termination"
	takedownField    = "Takedown"
)

func citedFindingsField(prefix string) string { return prefix + ".CitedFindingIDs" }

func sourceReportsField(prefix string) string { return prefix + ".Finding.SourceReportIDs" }

func sourceModerationReportsField(prefix string) string {
	return prefix + ".Finding.SourceModerationReportIDs"
}

func sourceAuthorityOrdersField(prefix string) string {
	return prefix + ".Finding.SourceAuthorityOrderIDs"
}

func validateSourceAuthorityOrders(field string, ids []uuid.UUID) error {
	if len(ids) > sanction.MaxSourceAuthorityOrders {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceAuthorityOrdersCount()).On(field)
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for i, id := range ids {
		if id == uuid.Nil() || seen[id] {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceAuthorityOrderDuplicate()).On(apperr.IndexedField(field, i))
		}
		seen[id] = true
	}
	return nil
}

func validateSourceReports(field string, ids []uuid.UUID) error {
	if len(ids) > sanction.MaxSourceReports {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceReportsCount(text.MeasureSourceReportsCountArgs{Max: sanction.MaxSourceReports})).On(field)
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for i, id := range ids {
		if id == uuid.Nil() || seen[id] {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "source report ids must be non-empty and unique").On(apperr.IndexedField(field, i))
		}
		seen[id] = true
	}
	return nil
}

func validateSourceModerationReports(field string, ids []uuid.UUID) error {
	if len(ids) > sanction.MaxSourceModerationReports {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceModerationReportsCount(text.MeasureSourceModerationReportsCountArgs{Max: sanction.MaxSourceModerationReports})).On(field)
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for i, id := range ids {
		if id == uuid.Nil() || seen[id] {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "source moderation report ids must be non-empty and unique").On(apperr.IndexedField(field, i))
		}
		seen[id] = true
	}
	return nil
}

func validateCreate(in *sanction.CreateMeasureInput, requireAdmin bool) error {
	if requireAdmin && (in.AutomatedDetection || in.AutomatedDecision != nil) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "automated decision fields cannot be set on an admin measure").On("AutomatedDetection")
	}
	if requireAdmin {
		if err := sanction.Positive(in.StoreID, in.AdminID); err != nil {
			return err
		}
	} else if err := sanction.Positive(in.StoreID); err != nil {
		return err
	}
	if err := sanction.OneOf(in.Kind, sanction.MeasureKindValues(), "Kind", apperr.ForUser(apperr.KindInvalidInput, text.MeasureKindInvalid())); err != nil {
		return err
	}
	var err error
	if in.Statement, err = sanction.Required(in.Statement, 2000, "Statement", func(n int) uitext.Message {
		return text.MeasureStatementLength(text.MeasureStatementLengthArgs{Max: n})
	}); err != nil {
		return err
	}
	if requireAdmin {
		if in.Note, err = sanction.Required(in.Note, 2000, "Note", func(int) uitext.Message { return text.NoteBodyLength() }); err != nil {
			return err
		}
	}
	in.EndsAt, in.ReviewBy = atMicrosecond(in.EndsAt), atMicrosecond(in.ReviewBy)
	bases := 0
	for _, present := range []bool{in.Violation != nil, in.Risk != nil, in.Termination != nil} {
		if present {
			bases++
		}
	}
	contentMatch := in.DerivedFromMeasureID != nil || in.Derivation != nil
	if contentMatch && (requireAdmin || in.RequestID == nil || in.DerivedFromMeasureID == nil || *in.DerivedFromMeasureID == uuid.Nil() || in.Derivation == nil || *in.Derivation != sanction.MeasureDerivationContentMatch || in.Kind != sanction.MeasureContentTakedown || in.Violation != nil || in.Risk != nil || in.Termination != nil) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "derived source of a content match measure is invalid").On("DerivedFromMeasureID")
	}
	validBases := bases == 1 || contentMatch && bases == 0
	if in.CaseID != nil && in.Violation == nil && (in.Termination == nil || in.Termination.Violation == nil) {
		return apperr.ForUser(apperr.KindInvalidInput, text.CaseMeasureViolationRequired()).On("CaseID")
	}
	switch {
	case !validBases:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "basis must be exactly one of violation, risk or termination").On(violationField)
	case (in.Kind == sanction.MeasureTermination) != (in.Termination != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "termination ground is required for, and only allowed on, a termination").On("Kind")
	case (in.Kind == sanction.MeasureContentTakedown) != (in.Takedown != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "content targets are required for, and only allowed on, a content takedown").On("Kind")
	}
	if in.Takedown != nil {
		if err := sanction.ValidateContentTargets(takedownField+".Contents", in.Takedown.Contents); err != nil {
			return err
		}
	}
	switch {
	case in.Violation != nil:
		if err := validateViolationBasis(violationField, in.Violation, policy.Assessable()); err != nil {
			return err
		}
		if in.Kind == sanction.MeasureContentTakedown && in.Violation.Finding != nil && !findingAppliesToContents(in.Violation.Finding.Category, in.Takedown.Contents) {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingCategoryNotApplicable()).On(violationField + ".Finding.Category")
		}
		if in.ReviewBy != nil {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingNoReviewBy()).On("ReviewBy")
		}
	case in.Risk != nil:
		if err := sanction.OneOf(in.Risk.Ground, seller.RiskGroundValues(), "Risk.Ground", apperr.ForUser(apperr.KindInvalidInput, text.MeasureRiskGroundInvalid())); err != nil {
			return err
		}
		if in.Kind != sanction.MeasureSuspension {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "a risk based measure must be a suspension").On("Kind")
		}
		if in.ReviewBy == nil {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "a risk based measure requires a review deadline").On("ReviewBy")
		}
	case contentMatch:
	default:
		if err := validateTermination(in); err != nil {
			return err
		}
	}
	switch {
	case in.Kind == sanction.MeasureWarning && in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.ActionUnavailableKindHasNoEndTime()).On("EndsAt")
	case in.Kind == sanction.MeasureContentTakedown && in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownNoEnd()).On("EndsAt")
	case in.Kind == sanction.MeasureSuspension && in.Violation != nil && in.EndsAt == nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationSuspensionNeedsEnd()).On("EndsAt")
	}
	return nil
}

func validateTermination(in *sanction.CreateMeasureInput) error {
	t := in.Termination
	if err := sanction.OneOf(t.Ground, sanction.TerminationGroundValues(), terminationField+".Ground", apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationGroundInvalid())); err != nil {
		return err
	}
	switch {
	case in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNoEnd()).On("EndsAt")
	case in.ReviewBy != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNoReview()).On("ReviewBy")
	case t.Ground.ViolationRequirement() == seller.ViolationForbidden && t.Violation != nil:
		groundText, ok := uitext.Staff().SellerTerminationGround(string(t.Ground))
		if !ok {
			return fmt.Errorf("seller：文案目錄沒有終止事由 %q 的名稱", t.Ground)
		}
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationContractOnly(text.MeasureTerminationContractOnlyArgs{Ground: groundText.String()})).On(terminationField + ".Violation")
	case t.Ground.ViolationRequirement() == seller.ViolationRequired && (t.Violation == nil || len(t.Violation.CitedFindingIDs) == 0):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNeedsCitation(text.MeasureTerminationNeedsCitationArgs{Ground: groundTextOf(t.Ground), Days: citedMinDays(t.Ground)})).On(citedFindingsField(terminationField + ".Violation"))
	case (t.Ground == seller.GroundLinkedAccount) != (t.SourceMeasureID != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "source measure is required for, and only allowed on, a linked account termination").On(terminationField + ".SourceMeasureID")
	}
	if t.Violation != nil {
		return validateViolationBasis(terminationField+".Violation", t.Violation, policy.Assessable())
	}
	return nil
}

func validateViolationBasis(prefix string, b *sanction.ViolationBasis, categories []policy.Category) error {
	if b.Finding == nil && len(b.CitedFindingIDs) == 0 {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureBasisNeedsFinding()).On(prefix)
	}
	if f := b.Finding; f != nil {
		if err := validateSourceReports(sourceReportsField(prefix), f.SourceReportIDs); err != nil {
			return err
		}
		if err := validateSourceAuthorityOrders(sourceAuthorityOrdersField(prefix), f.SourceAuthorityOrderIDs); err != nil {
			return err
		}
		if err := validateSourceModerationReports(sourceModerationReportsField(prefix), f.SourceModerationReportIDs); err != nil {
			return err
		}
	}
	cited := citedFindingsField(prefix)
	if len(b.CitedFindingIDs) > sanction.MaxCitedFindings {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureCitedFindingsCount(text.MeasureCitedFindingsCountArgs{Max: sanction.MaxCitedFindings})).On(cited)
	}
	seen := make(map[uuid.UUID]bool, len(b.CitedFindingIDs))
	for i, id := range b.CitedFindingIDs {
		if id == uuid.Nil() || seen[id] {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "cited finding ids must be non-empty and unique").On(apperr.IndexedField(cited, i))
		}
		seen[id] = true
	}
	if f := b.Finding; f != nil {
		if err := sanction.OneOf(f.Category, categories, prefix+".Finding.Category", apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationCategoryInvalid())); err != nil {
			return err
		}
		if err := sanction.OneOf(f.Severity, sanction.SeverityValues(), prefix+".Finding.Severity", apperr.ForUser(apperr.KindInvalidInput, text.MeasureSeverityInvalid())); err != nil {
			return err
		}
	}
	return nil
}

func findingAppliesToContents(category policy.Category, contents []sanction.TakedownContent) bool {
	if len(contents) == 0 {
		return false
	}
	for _, content := range contents {
		if !category.AppliesTo(contentkind.Kind(content.Kind)) {
			return false
		}
	}
	return true
}

func sortedUUIDs(ids []uuid.UUID) []uuid.UUID {
	return slices.SortedFunc(slices.Values(ids), uuid.UUID.Compare)
}

func sortedContents(refs []sanction.TakedownContent) []sanction.TakedownContent {
	return slices.SortedFunc(slices.Values(refs), func(a, b sanction.TakedownContent) int {
		if c := strings.Compare(string(a.Kind), string(b.Kind)); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
}

func requestHash(in sanction.CreateMeasureInput) []byte {
	h := idempotency.New()
	put := h.Put
	at := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.UTC().Format(time.RFC3339Nano)
	}
	put(strconv.FormatInt(in.StoreID, 10), string(in.Kind), in.Statement, at(in.EndsAt), at(in.ReviewBy), in.Note)
	if in.DerivedFromMeasureID != nil {
		put("DERIVED_FROM_MEASURE", in.DerivedFromMeasureID.String())
	}
	if in.Derivation != nil {
		put("DERIVATION", string(*in.Derivation))
	}
	violation := func(v *sanction.ViolationBasis) {
		put("VIOLATION")
		if f := v.Finding; f != nil {
			sources := sortedUUIDs(f.SourceReportIDs)
			put("FINDING", string(f.Category), string(f.Severity), strconv.Itoa(len(sources)))
			for _, id := range sources {
				put(id.String())
			}
			if orders := sortedUUIDs(f.SourceAuthorityOrderIDs); len(orders) > 0 {
				put("AUTHORITY_ORDERS", strconv.Itoa(len(orders)))
				for _, id := range orders {
					put(id.String())
				}
			}
			if reports := sortedUUIDs(f.SourceModerationReportIDs); len(reports) > 0 {
				put("MODERATION_REPORTS", strconv.Itoa(len(reports)))
				for _, id := range reports {
					put(id.String())
				}
			}
		} else {
			put("NO_FINDING")
		}
		cited := sortedUUIDs(v.CitedFindingIDs)
		put(strconv.Itoa(len(cited)))
		for _, id := range cited {
			put(id.String())
		}
	}
	if v := in.Violation; v != nil {
		violation(v)
	}
	if r := in.Risk; r != nil {
		put("RISK", string(r.Ground))
	}
	if t := in.Termination; t != nil {
		source := "-"
		if t.SourceMeasureID != nil {
			source = t.SourceMeasureID.String()
		}
		put("TERMINATION", string(t.Ground), source)
		if t.CancelUnshippedOrders != nil {
			put("CANCEL_UNSHIPPED_ORDERS", strconv.FormatBool(*t.CancelUnshippedOrders))
		}
		if t.Violation != nil {
			violation(t.Violation)
		}
	}
	if in.Takedown != nil {
		contents := sortedContents(in.Takedown.Contents)
		put("TAKEDOWN", strconv.Itoa(len(contents)))
		for _, c := range contents {
			put(string(c.Kind), c.ID.String())
		}
	}
	if in.SourceCaseID != nil {
		put("SOURCE_CASE", in.SourceCaseID.String())
	}
	if in.SourceAuthorityOrderID != nil {
		put("SOURCE_AUTHORITY_ORDER", in.SourceAuthorityOrderID.String())
	}
	if in.CaseID != nil {
		put("CASE", in.CaseID.String())
	}
	return h.Sum()
}

func (s *Service) Create(ctx context.Context, in sanction.CreateMeasureInput) (sanction.CreateMeasureResult, error) {
	if in.CaseID != nil {
		return sanction.CreateMeasureResult{}, errCaseNeedsLock()
	}
	return s.createAudited(ctx, in, nil)
}

func (s *Service) CreateForCase(ctx context.Context, in sanction.CreateMeasureInput, ownRows func(context.Context) error) (sanction.CreateMeasureResult, error) {
	if in.CaseID == nil || ownRows == nil {
		return sanction.CreateMeasureResult{}, errCaseNeedsLock()
	}
	return s.createAudited(ctx, in, ownRows)
}

func errCaseNeedsLock() error {
	return errors.New("moderation：帶案件的措施要經過鎖住案件的路徑")
}

func (s *Service) createAudited(ctx context.Context, in sanction.CreateMeasureInput, ownRows func(context.Context) error) (sanction.CreateMeasureResult, error) {
	if err := validateCreate(&in, true); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	var hash []byte
	if in.RequestID != nil {
		hash = requestHash(in)
	}
	var result sanction.CreateMeasureResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := refuseCaseTakedown(ctx, store.New(s.d.DB.Conn(ctx)), in); err != nil {
			return err
		}
		var err error
		adminID := in.AdminID
		result, err = s.create(ctx, store.New(s.d.DB.Conn(ctx)), in, hash, sanction.MeasureActor{AdminID: &adminID}, true, nil, ownRows)
		if err != nil || result.Replayed {
			return err
		}
		detail := map[string]any{"store_id": in.StoreID, "kind": string(in.Kind)}
		if in.CaseID != nil {
			detail["case_id"] = in.CaseID.String()
		}
		return s.audit(ctx, in.AdminID, in.Action, result.Measure.ID, detail)
	})
	return result, err
}

func refuseCaseTakedown(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput) error {
	if in.CaseID == nil || in.Kind != sanction.MeasureContentTakedown {
		return nil
	}
	seen, err := q.GetCase(ctx, *in.CaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("moderation：讀取案件 %s：%w", *in.CaseID, err)
	}
	if model.TargetKind(seen.TargetKind).TakedownOutsideDecision() {
		return nil
	}
	locked, err := q.LockCaseTargetKind(ctx, *in.CaseID)
	if err != nil {
		return fmt.Errorf("moderation：鎖案件 %s：%w", *in.CaseID, err)
	}
	kind := model.TargetKind(locked)
	if !model.ActionTakedown.AllowedOn(kind) {
		return apperr.ForUser(apperr.KindInvalidInput, text.DecideActionNotForTarget()).On("Kind")
	}
	if kind.TakedownNeedsSubmission() {
		return apperr.ForUser(apperr.KindInvalidInput, text.CaseMeasureTakedownNeedsDecision()).On("Kind")
	}
	return nil
}

func (s *Service) CreateInTx(ctx context.Context, in sanction.CreateMeasureInput, ownRows func(context.Context) error) (sanction.CreateMeasureResult, error) {
	if in.RequestID != nil {
		return sanction.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id is not accepted when creating inside the caller transaction").On("RequestID")
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return sanction.CreateMeasureResult{}, errors.New("seller：CreateInTx 必須在呼叫方的 transaction 內呼叫")
	}
	if err := validateCreate(&in, true); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if in.CaseID != nil && ownRows == nil {
		return sanction.CreateMeasureResult{}, errCaseNeedsLock()
	}
	adminID := in.AdminID
	return s.create(ctx, store.New(s.d.DB.Conn(ctx)), in, nil, sanction.MeasureActor{AdminID: &adminID}, true, nil, ownRows)
}

func (s *Service) CreateContentMatchInTx(ctx context.Context, input sanction.CreateContentMatchMeasureInput) (sanction.CreateMeasureResult, error) {
	return s.createContentMatchInTx(ctx, input, false)
}

func (s *Service) createContentMatchInTx(ctx context.Context, input sanction.CreateContentMatchMeasureInput, sellerLocksHeld bool) (sanction.CreateMeasureResult, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return sanction.CreateMeasureResult{}, errors.New("seller：CreateContentMatchInTx 必須在呼叫方的 transaction 內呼叫")
	}
	if input.MatchEventID == uuid.Nil() {
		return sanction.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "match event id is required").On("MatchEventID")
	}
	if input.DerivedFromMeasureID == uuid.Nil() {
		return sanction.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "source measure id is required").On("DerivedFromMeasureID")
	}
	if err := sanction.Positive(input.StoreID); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	requestID := input.MatchEventID
	derivedFrom := input.DerivedFromMeasureID
	derivation := sanction.MeasureDerivationContentMatch
	in := sanction.CreateMeasureInput{
		RequestID: &requestID, StoreID: input.StoreID, Kind: sanction.MeasureContentTakedown,
		Statement:            input.Statement,
		DerivedFromMeasureID: &derivedFrom, Derivation: &derivation, Takedown: &input.Takedown,
	}
	if err := validateCreate(&in, false); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	target, err := s.d.Stores.StoreStanding(ctx, input.StoreID)
	if err != nil {
		return sanction.CreateMeasureResult{}, seller.StoreError(ctx, err)
	}
	root, err := q.MeasureByID(ctx, input.DerivedFromMeasureID)
	if err != nil {
		return sanction.CreateMeasureResult{}, seller.StoreError(ctx, err)
	}
	if !sellerLocksHeld {
		accounts := []int64{target.AccountID, root.AccountID}
		slices.Sort(accounts)
		accounts = slices.Compact(accounts)
		if err := s.d.Stores.LockAccountStores(ctx, accounts); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
		target, err = s.d.Stores.StoreStanding(ctx, input.StoreID)
		if err != nil {
			return sanction.CreateMeasureResult{}, seller.StoreError(ctx, err)
		}
		root, err = q.MeasureByID(ctx, input.DerivedFromMeasureID)
		if err != nil {
			return sanction.CreateMeasureResult{}, seller.StoreError(ctx, err)
		}
	}
	if root.Status != string(sanction.MeasureStatusEnforced) || root.Kind != string(sanction.MeasureContentTakedown) || root.LeadFindingID == nil {
		return sanction.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "source content takedown is no longer active")
	}
	finding, err := q.ViolationByID(ctx, *root.LeadFindingID)
	if err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	in.PrimaryCategory = policy.Category(finding.Category)
	hash := requestHash(in)
	cause := sanction.MeasureSystemCauseContentMatch
	return s.create(ctx, q, in, hash, sanction.MeasureActor{SystemCause: &cause}, false, &target, nil)
}

func actorRequest(in sanction.MeasureActor) (adminID *int64, systemCause *string) {
	if in.AdminID != nil {
		adminID = in.AdminID
	}
	if in.SystemCause != nil {
		value := string(*in.SystemCause)
		systemCause = &value
	}
	return adminID, systemCause
}

func (s *Service) replayOf(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, actor sanction.MeasureActor, hash []byte) (sanction.CreateMeasureResult, bool, error) {
	row, err := measureByRequest(ctx, q, actor, in.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.CreateMeasureResult{}, false, nil
	}
	if err != nil {
		return sanction.CreateMeasureResult{}, false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return sanction.CreateMeasureResult{}, false, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for a different request").On("RequestID")
	}
	measure, err := s.readRow(ctx, q, row, detailAdmin, s.now())
	return sanction.CreateMeasureResult{Measure: measure, Replayed: true}, true, err
}

func measureByRequest(ctx context.Context, q *store.Queries, actor sanction.MeasureActor, requestID *uuid.UUID) (store.ModerationMeasure, error) {
	if actor.AdminID != nil {
		return q.MeasureByAdminRequest(ctx, store.MeasureByAdminRequestParams{AdminID: actor.AdminID, RequestID: requestID})
	}
	cause := string(*actor.SystemCause)
	return q.MeasureBySystemRequest(ctx, store.MeasureBySystemRequestParams{SystemCause: &cause, RequestID: requestID})
}

func (s *Service) create(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, hash []byte, actor sanction.MeasureActor, createNote bool, lockedStore *seller.StoreStanding, ownRows func(context.Context) error) (sanction.CreateMeasureResult, error) {
	automatedDetection := actor.SystemCause != nil || in.AutomatedDetection
	automatedDecision := sanction.AutomatedDecisionNot
	if automatedDetection {
		automatedDecision = sanction.AutomatedDecisionFully
	}
	if in.AutomatedDecision != nil {
		automatedDecision = *in.AutomatedDecision
	}
	now := s.now()
	var err error
	var locked seller.StoreStanding
	if lockedStore != nil {
		locked = *lockedStore
	} else {
		locked, err = s.lockStints(ctx, q, in)
		if err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	primaryCategory := in.PrimaryCategory
	if in.RequestID != nil {
		if result, ok, err := s.replayOf(ctx, q, in, actor, hash); err != nil || ok {
			return result, err
		}
	}
	if err := s.checkTarget(ctx, q, in, locked); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if err := checkNoActiveTakedown(ctx, q, in); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if in.EndsAt != nil && !in.EndsAt.After(now) {
		return sanction.CreateMeasureResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureEndsInPast()).On("EndsAt")
	}
	if in.ReviewBy != nil && (!in.ReviewBy.After(now) || in.ReviewBy.After(now.Add(sanction.ReviewWindow))) {
		return sanction.CreateMeasureResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureReviewByRange()).On("ReviewBy")
	}
	if in.SourceCaseID != nil {
		if err := checkSourceCase(ctx, q, *in.SourceCaseID, in.StoreID); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	if in.SourceAuthorityOrderID != nil {
		if err := checkNamingOrders(ctx, q, []uuid.UUID{*in.SourceAuthorityOrderID}, locked.AccountID, in.StoreID, func(int) string { return "SourceAuthorityOrderID" }); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	violation, field := in.Violation, violationField
	if in.Termination != nil {
		violation, field = in.Termination.Violation, terminationField+".Violation"
		if err := s.checkTermination(ctx, q, in, locked, now); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	measureID := uuid.NewV7()
	var plan findingPlan
	if violation != nil {
		if plan, err = s.planFindings(ctx, q, locked, measureID, in, violation, field, now); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
		primaryCategory = plan.category
	}
	adminID, systemCause := actorRequest(actor)
	params := store.InsertMeasureParams{
		ID: measureID, AccountID: locked.AccountID, StoreID: &in.StoreID, Kind: string(in.Kind), Basis: string(sanction.BasisRisk),
		ReviewBy: in.ReviewBy, Statement: in.Statement, StartsAt: now, EndsAt: in.EndsAt, RequestID: in.RequestID, AdminID: adminID, SystemCause: systemCause,
		AutomatedDetection: automatedDetection, AutomatedDecision: string(automatedDecision), Now: now,
		SourceCaseID: in.SourceCaseID, SourceAuthorityOrderID: in.SourceAuthorityOrderID,
	}
	params.DerivedFromMeasureID = in.DerivedFromMeasureID
	if in.Derivation != nil {
		derivation := string(*in.Derivation)
		params.Derivation = &derivation
	}
	if in.RequestID != nil {
		params.RequestHash = hash
	}
	switch {
	case in.Risk != nil:
		params.RiskGround = (*string)(&in.Risk.Ground)
	case violation != nil:
		params.Basis = string(sanction.BasisViolation)
		params.LeadFindingID = &plan.lead
	default:
		params.Basis = string(sanction.BasisContract)
	}
	if t := in.Termination; t != nil {
		params.TerminationGround = (*string)(&t.Ground)
		params.DerivedFromMeasureID = t.SourceMeasureID
		if t.Ground == seller.GroundLinkedAccount {
			derivation := string(sanction.MeasureDerivationLinkedAccount)
			params.Derivation = &derivation
		}
		params.StartsAt = sanction.TerminationStart(t.Ground, now)
		sourceCancels := false
		if t.Ground == seller.GroundLinkedAccount {
			source, err := q.MeasureByID(ctx, *t.SourceMeasureID)
			if err != nil {
				return sanction.CreateMeasureResult{}, err
			}
			sourceCancels = source.CancelUnshippedOrders
		}
		params.CancelUnshippedOrders = t.CancelsUnshippedOrders(sourceCancels)
	}
	var contents []contentkind.ContentRef
	evidenceSnapshots := make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef)
	if in.Takedown != nil {
		for _, c := range sortedContents(in.Takedown.Contents) {
			contents = append(contents, c.ContentRef)
			if c.EvidenceRef != nil {
				evidenceSnapshots[c.ContentRef] = *c.EvidenceRef
			}
		}
	}
	created := sanction.MeasureCreated{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: measureID, StoreID: in.StoreID, AccountID: locked.AccountID,
		DerivedFromMeasureID: params.DerivedFromMeasureID, PrimaryCategory: primaryCategory, Kind: in.Kind, Basis: seller.MeasureBasis(params.Basis), StartsAt: params.StartsAt, EndsAt: in.EndsAt, Contents: contents, EvidenceSnapshots: evidenceSnapshots,
	}
	if in.Risk != nil {
		created.RiskGround = &in.Risk.Ground
	}
	if in.Termination != nil {
		created.TerminationGround = &in.Termination.Ground
	}
	if in.Kind == sanction.MeasureContentTakedown {
		frozen, err := s.d.Content.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: created.MeasureID, DerivedFromMeasureID: created.DerivedFromMeasureID, StoreID: created.StoreID, AccountID: created.AccountID,
			PrimaryCategory: created.PrimaryCategory, OccurredAt: created.OccurredAt, EndsAt: created.EndsAt, Contents: created.Contents, EvidenceSnapshots: created.EvidenceSnapshots,
		})
		if err != nil {
			return sanction.CreateMeasureResult{}, err
		}
		created.EvidenceSnapshots = frozen
	}
	if err := events.Publish(ctx, s.d.Events, created); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if err := s.takeEffect(ctx, q, in, store.ModerationMeasure{
		ID: measureID, AccountID: params.AccountID, StoreID: params.StoreID, Kind: params.Kind, Basis: params.Basis,
		TerminationGround: params.TerminationGround, RiskGround: params.RiskGround, StartsAt: params.StartsAt, EndsAt: params.EndsAt,
	}, locked, now); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if ownRows != nil {
		if err := ownRows(ctx); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	var linked *uuid.UUID
	if in.CaseID == nil && actor.AdminID != nil && in.Kind != sanction.MeasureContentTakedown {
		if linked, err = lockStoreTargetCase(ctx, q, in.StoreID); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	if violation != nil {
		if err := s.writeFindings(ctx, q, locked, in, violation, field, plan); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	row, err := ledger.AddMeasure(ctx, q, params)
	if errors.Is(err, pgx.ErrNoRows) && in.RequestID != nil {
		return sanction.CreateMeasureResult{}, s.requestIDTakenElsewhere(ctx, q, in, actor, hash)
	}
	if err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if err := ledger.Cite(ctx, q, measureID, plan.ids...); err != nil {
		return sanction.CreateMeasureResult{}, err
	}
	if in.CaseID != nil {
		if err := ledger.LinkCase(ctx, q, ledger.CaseLink{CaseID: *in.CaseID, MeasureID: measureID, Relation: model.RelationCreated, AdminID: in.AdminID, At: now}); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	if linked != nil {
		if err := ledger.LinkCase(ctx, q, ledger.CaseLink{CaseID: *linked, MeasureID: measureID, Relation: model.RelationLinked, AdminID: in.AdminID, At: now}); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	if actor.AdminID != nil && createNote {
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: uuid.NewV7(), MeasureID: &measureID, AdminID: *actor.AdminID, Body: in.Note, Now: now,
		}); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	if in.Takedown != nil {
		sorted := sortedContents(in.Takedown.Contents)
		for i := range sorted {
			if ref, ok := created.EvidenceSnapshots[sorted[i].ContentRef]; ok {
				v := ref
				sorted[i].EvidenceRef = &v
			}
		}
		if err := q.InsertMeasureContents(ctx, insertContentsParams(measureID, sorted)); err != nil {
			return sanction.CreateMeasureResult{}, err
		}
	}
	measure, err := s.readRow(ctx, q, row, detailAdmin, now)
	return sanction.CreateMeasureResult{Measure: measure}, err
}

func lockStoreTargetCase(ctx context.Context, q *store.Queries, storeID int64) (*uuid.UUID, error) {
	id, err := q.LockOpenStoreTargetCase(ctx, &storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("moderation：鎖店家 %d 的進行中案件：%w", storeID, err)
	}
	if err := q.BumpCaseVersion(ctx, id); err != nil {
		return nil, fmt.Errorf("moderation：前進案件版本：%w", err)
	}
	return &id, nil
}

func insertContentsParams(measureID uuid.UUID, contents []sanction.TakedownContent) store.InsertMeasureContentsParams {
	n := len(contents)
	p := store.InsertMeasureContentsParams{
		MeasureID: measureID, Kinds: make([]string, n), Ids: make([]uuid.UUID, n), EvidenceOwnerKinds: make([]string, n), EvidenceSnapshotIds: make([]uuid.UUID, n),
	}
	for i, c := range contents {
		p.Kinds[i], p.Ids[i] = string(c.Kind), c.ID
		if c.EvidenceRef != nil {
			p.EvidenceOwnerKinds[i] = string(c.EvidenceRef.OwnerKind)
			p.EvidenceSnapshotIds[i] = c.EvidenceRef.SnapshotID
		}
	}
	return p
}

func checkNoActiveTakedown(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput) error {
	if in.Takedown == nil {
		return nil
	}
	kinds, ids := make([]string, len(in.Takedown.Contents)), make([]uuid.UUID, len(in.Takedown.Contents))
	for i, c := range in.Takedown.Contents {
		kinds[i], ids[i] = string(c.Kind), c.ID
	}
	taken, err := q.ActiveTakedownOfContents(ctx, store.ActiveTakedownOfContentsParams{Kinds: kinds, Ids: ids})
	if err != nil {
		return err
	}
	if taken {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
	}
	return nil
}

func (s *Service) ActiveTakedownOfContent(ctx context.Context, ref contentkind.ContentRef) (*uuid.UUID, error) {
	id, err := store.New(s.d.DB.Conn(ctx)).ActiveTakedownOfContent(ctx, store.ActiveTakedownOfContentParams{ContentKind: string(ref.Kind), ContentID: ref.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (s *Service) requestIDTakenElsewhere(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, actor sanction.MeasureActor, hash []byte) error {
	existing, err := measureByRequest(ctx, q, actor, in.RequestID)
	if err != nil {
		return err
	}
	if bytes.Equal(existing.RequestHash, hash) {
		return fmt.Errorf("seller：request_id 已存在且內容相同，卻沒有在鎖住帳號後查到（措施 %s）", existing.ID)
	}
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for a different request").On("RequestID")
}

func (s *Service) takeEffect(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, row store.ModerationMeasure, locked seller.StoreStanding, now time.Time) error {
	if !in.Kind.Restrictive() {
		return nil
	}
	if err := s.writeRestriction(ctx, row); err != nil {
		return err
	}
	if err := s.d.Stores.RecordRestrictionIdentities(ctx, row.ID, locked.AccountID); err != nil {
		return err
	}
	if in.Kind == sanction.MeasureSuspension && in.EndsAt != nil {
		if err := s.d.Stores.ScheduleRestrictionExpiry(ctx, row.ID, *in.EndsAt); err != nil {
			return err
		}
	}
	if in.Kind == sanction.MeasureTermination {
		if err := scheduleTermination(ctx, s.d.Jobs, row.ID, row.StartsAt); err != nil {
			return err
		}
		if err := s.holdTerminationClosedStores(ctx, locked.AccountID); err != nil {
			return err
		}
		if source := in.Termination.SourceMeasureID; source != nil {
			if err := s.holdSourceAppeals(ctx, *source, locked.AccountID); err != nil {
				return err
			}
		}
	}
	immediate := in.Termination == nil || in.Termination.Ground != seller.GroundNotice
	if immediate {
		return s.d.Stores.RecomputeSuspension(ctx, locked.AccountID, now)
	}
	return nil
}

func (s *Service) lockStints(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput) (seller.StoreStanding, error) {
	if err := sanction.Positive(in.StoreID); err != nil {
		return seller.StoreStanding{}, err
	}
	owner, err := s.d.Stores.StoreStanding(ctx, in.StoreID)
	if err != nil {
		return seller.StoreStanding{}, seller.StoreError(ctx, err)
	}
	accounts := []int64{owner.AccountID}
	if t := in.Termination; t != nil && t.SourceMeasureID != nil {
		source, err := q.MeasureByID(ctx, *t.SourceMeasureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return seller.StoreStanding{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureNotFound()).On(terminationField + ".SourceMeasureID")
		}
		if err != nil {
			return seller.StoreStanding{}, err
		}
		accounts = append(accounts, source.AccountID)
	}
	if in.Kind.Restrictive() {
		if _, err := s.d.Identity.LockAccount(ctx, owner.AccountID); err != nil {
			return seller.StoreStanding{}, err
		}
	}
	if err := s.d.Stores.LockAccountStores(ctx, accounts); err != nil {
		return seller.StoreStanding{}, err
	}
	locked, err := s.d.Stores.StoreStanding(ctx, in.StoreID)
	if err != nil {
		return seller.StoreStanding{}, seller.StoreError(ctx, err)
	}
	return locked, nil
}

func (s *Service) checkTarget(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, locked seller.StoreStanding) error {
	target := seller.TerminationTarget{Closed: locked.Closed}
	if !target.Closed {
		return nil
	}
	if in.Termination == nil {
		if reasons := (seller.Store{Status: seller.Closed}).ActionUnavailableReasons(seller.StoreActionCreateMeasure); len(reasons) > 0 {
			return seller.ErrStoreActionUnavailable(reasons, seller.StoreActionCreateMeasure)
		}
		return nil
	}
	latest, err := s.d.Stores.LatestStoreStanding(ctx, locked.AccountID)
	if err != nil {
		return err
	}
	target.LatestOfAccount = latest.StoreID == locked.StoreID
	switch target.BlockFor(in.Termination.Ground) {
	case seller.TerminationBlockStoreClosed:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.TerminationUnavailableStoreClosed())
	case seller.TerminationBlockStoreSuperseded:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.TerminationUnavailableStoreSuperseded())
	}
	return nil
}

func (s *Service) checkTermination(ctx context.Context, q *store.Queries, in sanction.CreateMeasureInput, locked seller.StoreStanding, now time.Time) error {
	t := in.Termination
	if age := t.Ground.CitedFindingMinAge(); age > 0 {
		qualifying, err := q.QualifyingCitedFindings(ctx, store.QualifyingCitedFindingsParams{
			Ids: t.Violation.CitedFindingIDs, AccountID: locked.AccountID, OlderThan: now.Add(-age),
		})
		if err != nil {
			return err
		}
		if len(qualifying) == 0 {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationCitationTooNew(text.MeasureTerminationCitationTooNewArgs{Ground: groundTextOf(t.Ground), Days: citedMinDays(t.Ground)})).On(citedFindingsField(terminationField + ".Violation"))
		}
	}
	if t.Ground != seller.GroundLinkedAccount {
		return nil
	}
	sourceField := terminationField + ".SourceMeasureID"
	source, err := q.MeasureByID(ctx, *t.SourceMeasureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureNotFound()).On(sourceField)
	}
	if err != nil {
		return err
	}
	switch sanction.LinkedSourceOf(source.Status, source.Kind, source.TerminationGround, source.AccountID).BlockFor(locked.AccountID) {
	case sanction.LinkedSourceRevoked:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureRevoked()).On(sourceField)
	case sanction.LinkedSourceNotEligible:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureNotImmediate()).On(sourceField)
	case sanction.LinkedSourceSameAccount:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureSameAccount()).On(sourceField)
	}
	exists, err := q.LinkedMeasureExists(ctx, store.LinkedMeasureExistsParams{DerivedFromMeasureID: &source.ID, AccountID: locked.AccountID})
	if err != nil {
		return err
	}
	if exists {
		return apperr.ForUser(apperr.KindAlreadyExists, text.MeasureLinkedTerminationExists())
	}
	hits, err := s.d.Linked.LinkedAccountHits(ctx, now, source.ID, source.AccountID, &locked.AccountID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(hits, func(h seller.LinkedHit) bool { return h.Identity.CountsAsGround() }) {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureIdentityNotMatched()).On(sourceField)
	}
	return nil
}

type findingPlan struct {
	lead     uuid.UUID
	category policy.Category
	ids      []uuid.UUID
	finding  *store.InsertViolationParams
}

func (s *Service) planFindings(ctx context.Context, q *store.Queries, locked seller.StoreStanding, measureID uuid.UUID, in sanction.CreateMeasureInput, v *sanction.ViolationBasis, field string, now time.Time) (findingPlan, error) {
	var plan findingPlan
	hasLead := false
	if f := v.Finding; f != nil {
		severity, escalatedFrom, err := escalate(ctx, q, locked.AccountID, f.Severity, now)
		if err != nil {
			return findingPlan{}, err
		}
		plan.finding = &store.InsertViolationParams{
			ID: uuid.NewV7(), StoreID: &in.StoreID, AccountID: locked.AccountID, Category: string(f.Category),
			Severity: string(severity), EscalatedFrom: (*string)(escalatedFrom), OriginMeasureID: &measureID, CaseID: in.CaseID, AdminID: in.AdminID, Now: now,
		}
		plan.ids = append(plan.ids, plan.finding.ID)
		plan.lead, hasLead = plan.finding.ID, true
		plan.category = f.Category
	}
	if len(v.CitedFindingIDs) > 0 {
		rows, err := q.ViolationsByIDs(ctx, v.CitedFindingIDs)
		if err != nil {
			return findingPlan{}, err
		}
		byID := make(map[uuid.UUID]store.ModerationViolation, len(rows))
		for _, r := range rows {
			byID[r.ID] = r
		}
		cited := make([]sanction.Violation, 0, len(v.CitedFindingIDs))
		for i, id := range v.CitedFindingIDs {
			row, ok := byID[id]
			if !ok || row.AccountID != locked.AccountID || row.Status != string(sanction.ViolationStatusEnforced) {
				return findingPlan{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureCitedFindingInvalid()).On(apperr.IndexedField(citedFindingsField(field), i))
			}
			cited = append(cited, toViolation(row, nil))
		}
		plan.ids = append(plan.ids, v.CitedFindingIDs...)
		if !hasLead {
			picked, _ := sanction.LeadFindingOf(cited)
			plan.lead, hasLead = picked.ID, true
			plan.category = picked.Category
		}
	}
	if !hasLead {
		return findingPlan{}, errors.New("seller：依據沒有任何認定")
	}
	return plan, nil
}

func (s *Service) writeFindings(ctx context.Context, q *store.Queries, locked seller.StoreStanding, in sanction.CreateMeasureInput, v *sanction.ViolationBasis, field string, plan findingPlan) error {
	f := v.Finding
	if f == nil {
		return nil
	}
	if err := lockSourceReports(ctx, q, in.StoreID, sourceReportsField(field), f.SourceReportIDs); err != nil {
		return err
	}
	if len(f.SourceAuthorityOrderIDs) > 0 {
		orders := sortedUUIDs(f.SourceAuthorityOrderIDs)
		if err := checkNamingOrders(ctx, q, orders, locked.AccountID, in.StoreID, func(i int) string {
			return apperr.IndexedField(sourceAuthorityOrdersField(field), slices.Index(f.SourceAuthorityOrderIDs, orders[i]))
		}); err != nil {
			return err
		}
	}
	_, err := ledger.AddFinding(ctx, q, ledger.Finding{
		Violation: *plan.finding, ReportIDs: f.SourceReportIDs, ModerationReportIDs: f.SourceModerationReportIDs, AuthorityOrderIDs: f.SourceAuthorityOrderIDs,
	})
	return err
}

func lockSourceReports(ctx context.Context, q *store.Queries, storeID int64, field string, ids []uuid.UUID) error {
	for _, id := range sortedUUIDs(ids) {
		row, err := q.LockReport(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.ReportNotFound())
		}
		if err != nil {
			return err
		}
		if row.StoreID != storeID {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceReportOtherStore()).On(apperr.IndexedField(field, slices.Index(ids, id)))
		}
		report := sanction.Report{}
		if row.Outcome != nil {
			outcome := sanction.Outcome(*row.Outcome)
			report.Outcome = &outcome
		}
		if !report.Supporting() {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.SourceReportNegated())
		}
	}
	return nil
}

func checkSourceCase(ctx context.Context, q *store.Queries, caseID uuid.UUID, storeID int64) error {
	c, err := q.CaseByID(ctx, caseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindInvalidInput, text.StoreCaseNotFound()).On("SourceCaseID")
	}
	if err != nil {
		return err
	}
	if c.StoreID != storeID {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceCaseOtherStore()).On("SourceCaseID")
	}
	facts := sanction.CaseFacts{Case: sanction.Case{ID: c.ID, StoreID: c.StoreID, Category: policy.Category(c.Category), ClosedAt: c.ClosedAt}}
	if blocks := facts.Availability().LinkMeasure; len(blocks) > 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text(sanction.CaseActionLinkMeasure))
	}
	return nil
}

func checkNamingOrders(ctx context.Context, q *store.Queries, ids []uuid.UUID, accountID, storeID int64, field func(int) string) error {
	named, err := q.OrdersNamingMeasureTarget(ctx, store.OrdersNamingMeasureTargetParams{OrderIds: ids, AccountID: accountID, StoreID: &storeID})
	if err != nil {
		return err
	}
	for i, id := range ids {
		j := slices.IndexFunc(named, func(r store.OrdersNamingMeasureTargetRow) bool { return r.ID == id })
		switch {
		case j < 0:
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceAuthorityOrderNotNaming()).On(field(i))
		case named[j].Revoked:
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceAuthorityOrderRevoked()).On(field(i))
		}
	}
	return nil
}

func escalate(ctx context.Context, q *store.Queries, accountID int64, severity sanction.Severity, now time.Time) (sanction.Severity, *sanction.Severity, error) {
	if severity != sanction.SeverityMedium {
		return severity, nil, nil
	}
	n, err := q.CountRecentMediumViolations(ctx, store.CountRecentMediumViolationsParams{
		AccountID: accountID, Since: now.Add(-sanction.EscalationWindow),
	})
	if err != nil {
		return "", nil, err
	}
	if n+1 < sanction.EscalationCount {
		return severity, nil, nil
	}
	from := sanction.SeverityMedium
	return sanction.SeverityHigh, &from, nil
}

func groundTextOf(g seller.TerminationGround) string {
	if text, ok := uitext.Staff().SellerTerminationGround(string(g)); ok {
		return text.String()
	}
	return string(g)
}

func citedMinDays(g seller.TerminationGround) int {
	return int(g.CitedFindingMinAge() / (24 * time.Hour))
}
