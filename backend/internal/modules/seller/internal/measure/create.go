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

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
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
	if len(ids) > model.MaxSourceAuthorityOrders {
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
	if len(ids) > model.MaxSourceReports {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceReportsCount(text.MeasureSourceReportsCountArgs{Max: model.MaxSourceReports})).On(field)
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
	if len(ids) > model.MaxSourceModerationReports {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceModerationReportsCount(text.MeasureSourceModerationReportsCountArgs{Max: model.MaxSourceModerationReports})).On(field)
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

func validateCreate(in *model.CreateMeasureInput, requireAdmin bool) error {
	if requireAdmin && (in.AutomatedDetection || in.AutomatedDecision != nil) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "automated decision fields cannot be set on an admin measure").On("AutomatedDetection")
	}
	if requireAdmin {
		if err := model.Positive(in.StoreID, in.AdminID); err != nil {
			return err
		}
	} else if err := model.Positive(in.StoreID); err != nil {
		return err
	}
	if err := model.OneOf(in.Kind, model.MeasureKindValues(), "Kind", apperr.ForUser(apperr.KindInvalidInput, text.MeasureKindInvalid())); err != nil {
		return err
	}
	var err error
	if in.StatementToSeller, err = model.Required(in.StatementToSeller, 2000, "StatementToSeller", func(n int) uitext.Message {
		return text.MeasureStatementLength(text.MeasureStatementLengthArgs{Max: n})
	}); err != nil {
		return err
	}
	if requireAdmin {
		if in.Note, err = model.Required(in.Note, 2000, "Note", func(int) uitext.Message { return text.NoteBodyLength() }); err != nil {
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
	if contentMatch && (requireAdmin || in.RequestID == nil || in.DerivedFromMeasureID == nil || *in.DerivedFromMeasureID == uuid.Nil() || in.Derivation == nil || *in.Derivation != model.MeasureDerivationContentMatch || in.Kind != model.MeasureContentTakedown || in.Violation != nil || in.Risk != nil || in.Termination != nil) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "derived source of a content match measure is invalid").On("DerivedFromMeasureID")
	}
	validBases := bases == 1 || contentMatch && bases == 0
	switch {
	case !validBases:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "basis must be exactly one of violation, risk or termination").On(violationField)
	case (in.Kind == model.MeasureTermination) != (in.Termination != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "termination ground is required for, and only allowed on, a termination").On("Kind")
	case (in.Kind == model.MeasureContentTakedown) != (in.Takedown != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "content targets are required for, and only allowed on, a content takedown").On("Kind")
	}
	if in.Takedown != nil {
		if err := model.ValidateContentTargets(takedownField+".Contents", in.Takedown.Contents); err != nil {
			return err
		}
	}
	switch {
	case in.Violation != nil:
		categories := policy.StoreAssessable()
		if in.Kind == model.MeasureContentTakedown {
			categories = policy.Assessable()
		}
		if err := validateViolationBasis(violationField, in.Violation, categories); err != nil {
			return err
		}
		if in.Kind == model.MeasureContentTakedown && in.Violation.Finding != nil && !findingAppliesToContents(in.Violation.Finding.Category, in.Takedown.Contents) {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingCategoryNotApplicable()).On(violationField + ".Finding.Category")
		}
		if in.ReviewBy != nil {
			return apperr.ForUser(apperr.KindInvalidInput, text.MeasureFindingNoReviewBy()).On("ReviewBy")
		}
	case in.Risk != nil:
		if err := model.OneOf(in.Risk.Ground, model.RiskGroundValues(), "Risk.Ground", apperr.ForUser(apperr.KindInvalidInput, text.MeasureRiskGroundInvalid())); err != nil {
			return err
		}
		if in.Kind != model.MeasureSuspension {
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
	case in.Kind == model.MeasureWarning && in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.ActionUnavailableKindHasNoEndTime()).On("EndsAt")
	case in.Kind == model.MeasureContentTakedown && in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownNoEnd()).On("EndsAt")
	case in.Kind == model.MeasureSuspension && in.Violation != nil && in.EndsAt == nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationSuspensionNeedsEnd()).On("EndsAt")
	}
	return nil
}

func validateTermination(in *model.CreateMeasureInput) error {
	t := in.Termination
	if err := model.OneOf(t.Ground, model.TerminationGroundValues(), terminationField+".Ground", apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationGroundInvalid())); err != nil {
		return err
	}
	switch {
	case in.EndsAt != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNoEnd()).On("EndsAt")
	case in.ReviewBy != nil:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNoReview()).On("ReviewBy")
	case t.Ground.ViolationRequirement() == model.ViolationForbidden && t.Violation != nil:
		groundText, ok := uitext.Staff().SellerTerminationGround(string(t.Ground))
		if !ok {
			return fmt.Errorf("seller：文案目錄沒有終止事由 %q 的名稱", t.Ground)
		}
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationContractOnly(text.MeasureTerminationContractOnlyArgs{Ground: groundText.String()})).On(terminationField + ".Violation")
	case t.Ground.ViolationRequirement() == model.ViolationRequired && (t.Violation == nil || len(t.Violation.CitedFindingIDs) == 0):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTerminationNeedsCitation(text.MeasureTerminationNeedsCitationArgs{Ground: groundTextOf(t.Ground), Days: citedMinDays(t.Ground)})).On(citedFindingsField(terminationField + ".Violation"))
	case (t.Ground == model.GroundLinkedAccount) != (t.SourceMeasureID != nil):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "source measure is required for, and only allowed on, a linked account termination").On(terminationField + ".SourceMeasureID")
	}
	if t.Violation != nil {
		return validateViolationBasis(terminationField+".Violation", t.Violation, policy.StoreAssessable())
	}
	return nil
}

func validateViolationBasis(prefix string, b *model.ViolationBasis, categories []policy.Category) error {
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
	if len(b.CitedFindingIDs) > model.MaxCitedFindings {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureCitedFindingsCount(text.MeasureCitedFindingsCountArgs{Max: model.MaxCitedFindings})).On(cited)
	}
	seen := make(map[uuid.UUID]bool, len(b.CitedFindingIDs))
	for i, id := range b.CitedFindingIDs {
		if id == uuid.Nil() || seen[id] {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "cited finding ids must be non-empty and unique").On(apperr.IndexedField(cited, i))
		}
		seen[id] = true
	}
	if f := b.Finding; f != nil {
		if err := model.OneOf(f.Category, categories, prefix+".Finding.Category", apperr.ForUser(apperr.KindInvalidInput, text.MeasureViolationCategoryInvalid())); err != nil {
			return err
		}
		if err := model.OneOf(f.Severity, model.SeverityValues(), prefix+".Finding.Severity", apperr.ForUser(apperr.KindInvalidInput, text.MeasureSeverityInvalid())); err != nil {
			return err
		}
	}
	return nil
}

func findingAppliesToContents(category policy.Category, contents []model.TakedownContent) bool {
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

func sortedContents(refs []model.TakedownContent) []model.TakedownContent {
	return slices.SortedFunc(slices.Values(refs), func(a, b model.TakedownContent) int {
		if c := strings.Compare(string(a.Kind), string(b.Kind)); c != 0 {
			return c
		}
		return a.ID.Compare(b.ID)
	})
}

func requestHash(in model.CreateMeasureInput) []byte {
	h := idempotency.New()
	put := h.Put
	at := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.UTC().Format(time.RFC3339Nano)
	}
	put(strconv.FormatInt(in.StoreID, 10), string(in.Kind), in.StatementToSeller, at(in.EndsAt), at(in.ReviewBy), in.Note)
	if in.DerivedFromMeasureID != nil {
		put("DERIVED_FROM_MEASURE", in.DerivedFromMeasureID.String())
	}
	if in.Derivation != nil {
		put("DERIVATION", string(*in.Derivation))
	}
	violation := func(v *model.ViolationBasis) {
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
	return h.Sum()
}

func (s *Service) Create(ctx context.Context, in model.CreateMeasureInput) (model.CreateMeasureResult, error) {
	if err := validateCreate(&in, true); err != nil {
		return model.CreateMeasureResult{}, err
	}
	var hash []byte
	if in.RequestID != nil {
		hash = requestHash(in)
	}
	var result model.CreateMeasureResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		adminID := in.AdminID
		result, err = s.create(ctx, store.New(s.d.DB.Conn(ctx)), in, hash, model.MeasureActor{AdminID: &adminID}, true, nil)
		return err
	})
	return result, err
}

func (s *Service) CreateInTx(ctx context.Context, in model.CreateMeasureInput) (model.CreateMeasureResult, error) {
	if in.RequestID != nil {
		return model.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id is not accepted when creating inside the caller transaction").On("RequestID")
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return model.CreateMeasureResult{}, errors.New("seller：CreateInTx 必須在呼叫方的 transaction 內呼叫")
	}
	if err := validateCreate(&in, true); err != nil {
		return model.CreateMeasureResult{}, err
	}
	adminID := in.AdminID
	return s.create(ctx, store.New(s.d.DB.Conn(ctx)), in, nil, model.MeasureActor{AdminID: &adminID}, true, nil)
}

func (s *Service) CreateContentMatchInTx(ctx context.Context, input model.CreateContentMatchMeasureInput) (model.CreateMeasureResult, error) {
	return s.createContentMatchInTx(ctx, input, false)
}

func (s *Service) createContentMatchInTx(ctx context.Context, input model.CreateContentMatchMeasureInput, sellerLocksHeld bool) (model.CreateMeasureResult, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return model.CreateMeasureResult{}, errors.New("seller：CreateContentMatchInTx 必須在呼叫方的 transaction 內呼叫")
	}
	if input.MatchEventID == uuid.Nil() {
		return model.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "match event id is required").On("MatchEventID")
	}
	if input.DerivedFromMeasureID == uuid.Nil() {
		return model.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "source measure id is required").On("DerivedFromMeasureID")
	}
	if err := model.Positive(input.StoreID); err != nil {
		return model.CreateMeasureResult{}, err
	}
	requestID := input.MatchEventID
	derivedFrom := input.DerivedFromMeasureID
	derivation := model.MeasureDerivationContentMatch
	in := model.CreateMeasureInput{
		RequestID: &requestID, StoreID: input.StoreID, Kind: model.MeasureContentTakedown,
		StatementToSeller:    input.StatementToSeller,
		DerivedFromMeasureID: &derivedFrom, Derivation: &derivation, Takedown: &input.Takedown,
	}
	if err := validateCreate(&in, false); err != nil {
		return model.CreateMeasureResult{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	target, err := q.StoreByID(ctx, input.StoreID)
	if err != nil {
		return model.CreateMeasureResult{}, model.Error(ctx, err)
	}
	root, err := q.MeasureByID(ctx, input.DerivedFromMeasureID)
	if err != nil {
		return model.CreateMeasureResult{}, model.Error(ctx, err)
	}
	if !sellerLocksHeld {
		accounts := []int64{target.AccountID, root.AccountID}
		slices.Sort(accounts)
		accounts = slices.Compact(accounts)
		if err := stint.LockAccounts(ctx, q, accounts); err != nil {
			return model.CreateMeasureResult{}, err
		}
		target, err = q.StoreByID(ctx, input.StoreID)
		if err != nil {
			return model.CreateMeasureResult{}, model.Error(ctx, err)
		}
		root, err = q.MeasureByID(ctx, input.DerivedFromMeasureID)
		if err != nil {
			return model.CreateMeasureResult{}, model.Error(ctx, err)
		}
	}
	if root.Status != string(model.MeasureStatusEnforced) || root.Kind != string(model.MeasureContentTakedown) || root.LeadFindingID == nil {
		return model.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "source content takedown is no longer active")
	}
	finding, err := q.ViolationByID(ctx, *root.LeadFindingID)
	if err != nil {
		return model.CreateMeasureResult{}, err
	}
	in.PrimaryCategory = policy.Category(finding.Category)
	hash := requestHash(in)
	cause := model.MeasureSystemCauseContentMatch
	return s.create(ctx, q, in, hash, model.MeasureActor{SystemCause: &cause}, false, &target)
}

func actorRequest(in model.MeasureActor) (adminID *int64, systemCause *string) {
	if in.AdminID != nil {
		adminID = in.AdminID
	}
	if in.SystemCause != nil {
		value := string(*in.SystemCause)
		systemCause = &value
	}
	return adminID, systemCause
}

func (s *Service) replayOf(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, actor model.MeasureActor, hash []byte) (model.CreateMeasureResult, bool, error) {
	row, err := measureByRequest(ctx, q, actor, in.RequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CreateMeasureResult{}, false, nil
	}
	if err != nil {
		return model.CreateMeasureResult{}, false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return model.CreateMeasureResult{}, false, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for a different request").On("RequestID")
	}
	measure, err := s.readRow(ctx, q, row, detailAdmin, s.now())
	return model.CreateMeasureResult{Measure: measure, Replayed: true}, true, err
}

func measureByRequest(ctx context.Context, q *store.Queries, actor model.MeasureActor, requestID *uuid.UUID) (store.SellerMeasure, error) {
	if actor.AdminID != nil {
		return q.MeasureByAdminRequest(ctx, store.MeasureByAdminRequestParams{AdminID: actor.AdminID, RequestID: requestID})
	}
	cause := string(*actor.SystemCause)
	return q.MeasureBySystemRequest(ctx, store.MeasureBySystemRequestParams{SystemCause: &cause, RequestID: requestID})
}

func (s *Service) create(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, hash []byte, actor model.MeasureActor, createNote bool, lockedStore *store.SellerStore) (model.CreateMeasureResult, error) {
	automatedDetection := actor.SystemCause != nil || in.AutomatedDetection
	automatedDecision := model.AutomatedDecisionNot
	if automatedDetection {
		automatedDecision = model.AutomatedDecisionFully
	}
	if in.AutomatedDecision != nil {
		automatedDecision = *in.AutomatedDecision
	}
	now := s.now()
	var err error
	var locked store.SellerStore
	if lockedStore != nil {
		locked = *lockedStore
	} else {
		locked, err = s.lockStints(ctx, q, in)
		if err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	primaryCategory := in.PrimaryCategory
	if in.RequestID != nil {
		if result, ok, err := s.replayOf(ctx, q, in, actor, hash); err != nil || ok {
			return result, err
		}
	}
	if err := s.checkTarget(ctx, q, in, locked); err != nil {
		return model.CreateMeasureResult{}, err
	}
	if err := checkNoActiveTakedown(ctx, q, in); err != nil {
		return model.CreateMeasureResult{}, err
	}
	if in.EndsAt != nil && !in.EndsAt.After(now) {
		return model.CreateMeasureResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureEndsInPast()).On("EndsAt")
	}
	if in.ReviewBy != nil && (!in.ReviewBy.After(now) || in.ReviewBy.After(now.Add(model.ReviewWindow))) {
		return model.CreateMeasureResult{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureReviewByRange()).On("ReviewBy")
	}
	if in.SourceCaseID != nil {
		if err := checkSourceCase(ctx, q, *in.SourceCaseID, in.StoreID); err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	if in.SourceAuthorityOrderID != nil {
		if err := checkNamingOrders(ctx, q, []uuid.UUID{*in.SourceAuthorityOrderID}, locked.AccountID, in.StoreID, func(int) string { return "SourceAuthorityOrderID" }); err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	violation, field := in.Violation, violationField
	if in.Termination != nil {
		violation, field = in.Termination.Violation, terminationField+".Violation"
		if err := s.checkTermination(ctx, q, in, locked, now); err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	measureID := uuid.NewV7()
	var plan findingPlan
	if violation != nil {
		if plan, err = s.planFindings(ctx, q, locked, measureID, in, violation, field, now); err != nil {
			return model.CreateMeasureResult{}, err
		}
		primaryCategory = plan.category
	}
	adminID, systemCause := actorRequest(actor)
	params := store.InsertMeasureParams{
		ID: measureID, AccountID: locked.AccountID, StoreID: in.StoreID, Kind: string(in.Kind), Basis: string(model.BasisRisk),
		ReviewBy: in.ReviewBy, StatementToSeller: in.StatementToSeller, StartsAt: now, EndsAt: in.EndsAt, RequestID: in.RequestID, AdminID: adminID, SystemCause: systemCause,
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
		params.Basis = string(model.BasisViolation)
		params.LeadFindingID = &plan.lead
	default:
		params.Basis = string(model.BasisContract)
	}
	if t := in.Termination; t != nil {
		params.TerminationGround = (*string)(&t.Ground)
		params.DerivedFromMeasureID = t.SourceMeasureID
		if t.Ground == model.GroundLinkedAccount {
			derivation := string(model.MeasureDerivationLinkedAccount)
			params.Derivation = &derivation
		}
		params.StartsAt = model.TerminationStart(t.Ground, now)
		sourceCancels := false
		if t.Ground == model.GroundLinkedAccount {
			source, err := q.MeasureByID(ctx, *t.SourceMeasureID)
			if err != nil {
				return model.CreateMeasureResult{}, err
			}
			sourceCancels = source.CancelUnshippedOrders
		}
		params.CancelUnshippedOrders = t.CancelsUnshippedOrders(sourceCancels)
	}
	var contents []model.ContentRef
	evidenceSnapshots := make(map[model.ContentRef]model.EvidenceSnapshotRef)
	if in.Takedown != nil {
		for _, c := range sortedContents(in.Takedown.Contents) {
			contents = append(contents, c.ContentRef)
			if c.EvidenceRef != nil {
				evidenceSnapshots[c.ContentRef] = *c.EvidenceRef
			}
		}
	}
	created := model.MeasureCreated{
		EventID: uuid.NewV7(), OccurredAt: now, MeasureID: measureID, StoreID: in.StoreID, AccountID: locked.AccountID,
		DerivedFromMeasureID: params.DerivedFromMeasureID, PrimaryCategory: primaryCategory, Kind: in.Kind, Basis: model.Basis(params.Basis), StartsAt: params.StartsAt, EndsAt: in.EndsAt, Contents: contents, EvidenceSnapshots: evidenceSnapshots,
	}
	if in.Risk != nil {
		created.RiskGround = &in.Risk.Ground
	}
	if in.Termination != nil {
		created.TerminationGround = &in.Termination.Ground
	}
	if err := events.Publish(ctx, s.d.Events, created); err != nil {
		return model.CreateMeasureResult{}, err
	}
	if err := s.takeEffect(ctx, q, in, store.SellerMeasure{
		ID: measureID, AccountID: params.AccountID, StoreID: params.StoreID, Kind: params.Kind, Basis: params.Basis,
		TerminationGround: params.TerminationGround, RiskGround: params.RiskGround, StartsAt: params.StartsAt, EndsAt: params.EndsAt,
	}, locked, now); err != nil {
		return model.CreateMeasureResult{}, err
	}
	if violation != nil {
		if err := s.writeFindings(ctx, q, locked, in, violation, field, plan); err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	var row store.SellerMeasure
	switch {
	case in.RequestID == nil:
		inserted, insertErr := q.InsertMeasure(ctx, params)
		err = insertErr
		row = store.SellerMeasure(inserted)
	case actor.AdminID != nil:
		inserted, insertErr := q.InsertMeasureWithAdminRequest(ctx, store.InsertMeasureWithAdminRequestParams(params))
		err = insertErr
		row = store.SellerMeasure(inserted)
	default:
		inserted, insertErr := q.InsertMeasureWithSystemRequest(ctx, store.InsertMeasureWithSystemRequestParams(params))
		err = insertErr
		row = store.SellerMeasure(inserted)
	}
	if errors.Is(err, pgx.ErrNoRows) && in.RequestID != nil {
		return model.CreateMeasureResult{}, s.requestIDTakenElsewhere(ctx, q, in, actor, hash)
	}
	if err != nil {
		return model.CreateMeasureResult{}, err
	}
	for _, id := range plan.ids {
		if err := q.InsertMeasureFinding(ctx, store.InsertMeasureFindingParams{MeasureID: measureID, ViolationID: id}); err != nil {
			return model.CreateMeasureResult{}, err
		}
	}
	if actor.AdminID != nil && createNote {
		if _, err := q.InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: uuid.NewV7(), MeasureID: &measureID, AdminID: *actor.AdminID, Body: in.Note, Now: now,
		}); err != nil {
			return model.CreateMeasureResult{}, err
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
			return model.CreateMeasureResult{}, err
		}
	}
	measure, err := s.readRow(ctx, q, row, detailAdmin, now)
	return model.CreateMeasureResult{Measure: measure}, err
}

func insertContentsParams(measureID uuid.UUID, contents []model.TakedownContent) store.InsertMeasureContentsParams {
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

func checkNoActiveTakedown(ctx context.Context, q *store.Queries, in model.CreateMeasureInput) error {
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

func (s *Service) ActiveTakedownOfContent(ctx context.Context, ref model.ContentRef) (*uuid.UUID, error) {
	id, err := store.New(s.d.DB.Conn(ctx)).ActiveTakedownOfContent(ctx, store.ActiveTakedownOfContentParams{ContentKind: string(ref.Kind), ContentID: ref.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (s *Service) requestIDTakenElsewhere(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, actor model.MeasureActor, hash []byte) error {
	existing, err := measureByRequest(ctx, q, actor, in.RequestID)
	if err != nil {
		return err
	}
	if bytes.Equal(existing.RequestHash, hash) {
		return fmt.Errorf("seller：request_id 已存在且內容相同，卻沒有在鎖住帳號後查到（措施 %s）", existing.ID)
	}
	return apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for a different request").On("RequestID")
}

func (s *Service) takeEffect(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, row store.SellerMeasure, locked store.SellerStore, now time.Time) error {
	if !in.Kind.Restrictive() {
		return nil
	}
	if err := WriteRestriction(ctx, q, row); err != nil {
		return err
	}
	if err := suspension.RecordIdentities(ctx, q, row.ID, locked.AccountID); err != nil {
		return err
	}
	if in.Kind == model.MeasureSuspension && in.EndsAt != nil {
		if err := suspension.ScheduleExpiry(ctx, s.d.Jobs, row.ID, *in.EndsAt); err != nil {
			return err
		}
	}
	if in.Kind == model.MeasureTermination {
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
	immediate := in.Termination == nil || in.Termination.Ground != model.GroundNotice
	if immediate {
		return s.d.Suspensions.Recompute(ctx, locked.AccountID, now)
	}
	return nil
}

func (s *Service) lockStints(ctx context.Context, q *store.Queries, in model.CreateMeasureInput) (store.SellerStore, error) {
	if err := model.Positive(in.StoreID); err != nil {
		return store.SellerStore{}, err
	}
	owner, err := q.StoreByID(ctx, in.StoreID)
	if err != nil {
		return store.SellerStore{}, model.Error(ctx, err)
	}
	accounts := []int64{owner.AccountID}
	if t := in.Termination; t != nil && t.SourceMeasureID != nil {
		source, err := q.MeasureByID(ctx, *t.SourceMeasureID)
		if errors.Is(err, pgx.ErrNoRows) {
			return store.SellerStore{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureNotFound()).On(terminationField + ".SourceMeasureID")
		}
		if err != nil {
			return store.SellerStore{}, err
		}
		accounts = append(accounts, source.AccountID)
	}
	if in.Kind.Restrictive() {
		if _, err := s.d.Identity.LockAccount(ctx, owner.AccountID); err != nil {
			return store.SellerStore{}, err
		}
	}
	if err := stint.LockAccounts(ctx, q, accounts); err != nil {
		return store.SellerStore{}, err
	}
	locked, err := q.StoreByID(ctx, in.StoreID)
	if err != nil {
		return store.SellerStore{}, model.Error(ctx, err)
	}
	return locked, nil
}

func (s *Service) checkTarget(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, locked store.SellerStore) error {
	target := model.TerminationTarget{Closed: locked.Status == string(model.Closed)}
	if !target.Closed {
		return nil
	}
	if in.Termination == nil {
		if reasons := stint.ToStore(locked).ActionUnavailableReasons(model.StoreActionCreateMeasure); len(reasons) > 0 {
			return model.ErrStoreActionUnavailable(reasons, model.StoreActionCreateMeasure)
		}
		return nil
	}
	latest, err := q.LatestStoreOfAccount(ctx, locked.AccountID)
	if err != nil {
		return err
	}
	target.LatestOfAccount = latest.StoreID == locked.StoreID
	switch target.BlockFor(in.Termination.Ground) {
	case model.TerminationBlockStoreClosed:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.TerminationUnavailableStoreClosed())
	case model.TerminationBlockStoreSuperseded:
		return apperr.ForUser(apperr.KindFailedPrecondition, text.TerminationUnavailableStoreSuperseded())
	}
	return nil
}

func (s *Service) checkTermination(ctx context.Context, q *store.Queries, in model.CreateMeasureInput, locked store.SellerStore, now time.Time) error {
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
	if t.Ground != model.GroundLinkedAccount {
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
	switch model.LinkedSourceOf(source.Status, source.Kind, source.TerminationGround, source.AccountID).BlockFor(locked.AccountID) {
	case model.LinkedSourceRevoked:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureRevoked()).On(sourceField)
	case model.LinkedSourceNotEligible:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureNotImmediate()).On(sourceField)
	case model.LinkedSourceSameAccount:
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceMeasureSameAccount()).On(sourceField)
	}
	exists, err := q.LinkedMeasureExists(ctx, store.LinkedMeasureExistsParams{DerivedFromMeasureID: &source.ID, AccountID: locked.AccountID})
	if err != nil {
		return err
	}
	if exists {
		return apperr.ForUser(apperr.KindAlreadyExists, text.MeasureLinkedTerminationExists())
	}
	hits, err := s.d.Linked.LinkedAccountHits(ctx, q, now, source.ID, source.AccountID, &locked.AccountID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(hits, func(h model.LinkedHit) bool { return h.Identity.CountsAsGround() }) {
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

func (s *Service) planFindings(ctx context.Context, q *store.Queries, locked store.SellerStore, measureID uuid.UUID, in model.CreateMeasureInput, v *model.ViolationBasis, field string, now time.Time) (findingPlan, error) {
	var plan findingPlan
	hasLead := false
	if f := v.Finding; f != nil {
		severity, escalatedFrom, err := escalate(ctx, q, locked.AccountID, f.Severity, now)
		if err != nil {
			return findingPlan{}, err
		}
		plan.finding = &store.InsertViolationParams{
			ID: uuid.NewV7(), StoreID: in.StoreID, AccountID: locked.AccountID, Category: string(f.Category),
			Severity: string(severity), EscalatedFrom: (*string)(escalatedFrom), OriginMeasureID: measureID, AdminID: in.AdminID, Now: now,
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
		byID := make(map[uuid.UUID]store.SellerViolation, len(rows))
		for _, r := range rows {
			byID[r.ID] = r
		}
		cited := make([]model.Violation, 0, len(v.CitedFindingIDs))
		for i, id := range v.CitedFindingIDs {
			row, ok := byID[id]
			if !ok || row.AccountID != locked.AccountID || row.Status != string(model.ViolationStatusEnforced) {
				return findingPlan{}, apperr.ForUser(apperr.KindInvalidInput, text.MeasureCitedFindingInvalid()).On(apperr.IndexedField(citedFindingsField(field), i))
			}
			cited = append(cited, toViolation(row, nil))
		}
		plan.ids = append(plan.ids, v.CitedFindingIDs...)
		if !hasLead {
			picked, _ := model.LeadFindingOf(cited)
			plan.lead, hasLead = picked.ID, true
			plan.category = picked.Category
		}
	}
	if !hasLead {
		return findingPlan{}, errors.New("seller：依據沒有任何認定")
	}
	return plan, nil
}

func (s *Service) writeFindings(ctx context.Context, q *store.Queries, locked store.SellerStore, in model.CreateMeasureInput, v *model.ViolationBasis, field string, plan findingPlan) error {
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
	row, err := q.InsertViolation(ctx, *plan.finding)
	if err != nil {
		return err
	}
	if len(f.SourceReportIDs) > 0 {
		if err := q.InsertFindingReports(ctx, store.InsertFindingReportsParams{ViolationID: row.ID, ReportIds: f.SourceReportIDs}); err != nil {
			return err
		}
	}
	if len(f.SourceModerationReportIDs) > 0 {
		if err := q.InsertFindingModerationReports(ctx, store.InsertFindingModerationReportsParams{ViolationID: row.ID, ReportIds: f.SourceModerationReportIDs}); err != nil {
			return err
		}
	}
	if len(f.SourceAuthorityOrderIDs) > 0 {
		return q.InsertFindingAuthorityOrders(ctx, store.InsertFindingAuthorityOrdersParams{ViolationID: row.ID, OrderIds: f.SourceAuthorityOrderIDs})
	}
	return nil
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
		report := model.Report{}
		if row.Outcome != nil {
			outcome := model.Outcome(*row.Outcome)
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
		return apperr.ForUser(apperr.KindInvalidInput, text.CaseNotFound()).On("SourceCaseID")
	}
	if err != nil {
		return err
	}
	if c.StoreID != storeID {
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureSourceCaseOtherStore()).On("SourceCaseID")
	}
	facts := model.CaseFacts{Case: model.Case{ID: c.ID, StoreID: c.StoreID, Category: policy.Category(c.Category), ClosedAt: c.ClosedAt}}
	if blocks := facts.Availability().LinkMeasure; len(blocks) > 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text(model.CaseActionLinkMeasure))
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

func escalate(ctx context.Context, q *store.Queries, accountID int64, severity model.Severity, now time.Time) (model.Severity, *model.Severity, error) {
	if severity != model.SeverityMedium {
		return severity, nil, nil
	}
	n, err := q.CountRecentMediumViolations(ctx, store.CountRecentMediumViolationsParams{
		AccountID: accountID, Since: now.Add(-model.EscalationWindow),
	})
	if err != nil {
		return "", nil, err
	}
	if n+1 < model.EscalationCount {
		return severity, nil, nil
	}
	from := model.SeverityMedium
	return model.SeverityHigh, &from, nil
}

func groundTextOf(g model.TerminationGround) string {
	if text, ok := uitext.Staff().SellerTerminationGround(string(g)); ok {
		return text.String()
	}
	return string(g)
}

func citedMinDays(g model.TerminationGround) int {
	return int(g.CitedFindingMinAge() / (24 * time.Hour))
}
