package rfq

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/search"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type PreviewPublicationInput struct {
	BuyerID                            ids.BuyerID
	RequestID                          ids.ProcurementRequestID
	ClientRequestID                    uuid.UUID
	ExpectedRevisionID                 ids.RequestRevisionID
	LowerBoundAmount, UpperBoundAmount int64
	BuyerNote                          string
	ExactMatchRequired                 bool
	CandidateSetID                     ids.CandidateSetID
	SelectedCandidateIDs               []ids.CandidateID
	ResponseDeadline                   *time.Time
}

func (s Service) PreviewPublication(ctx context.Context, in PreviewPublicationInput) (model.PublicationPreview, error) {
	note, err := checkInput(uitext.LocaleFrom(ctx), in)
	if err != nil {
		return model.PublicationPreview{}, err
	}
	var out model.PublicationPreview
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		var err error
		if out, err = replayApproval(ctx, q, in, note); err != nil || !out.ApprovalID.IsZero() {
			return err
		}
		now := s.Now()
		deadline := deadlineOf(in.ResponseDeadline, now)
		if DeadlinePassed(deadline, now) {
			return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorDeadlinePast(uitext.LocaleFrom(ctx))).On("ResponseDeadline")
		}
		if deadline.After(twtime.Day(now).AddDate(0, 0, MaxResponseDays)) {
			return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorDeadlineTooFar(uitext.LocaleFrom(ctx), proctext.ErrorDeadlineTooFarArgs{Max: MaxResponseDays})).On("ResponseDeadline")
		}
		req, rev, err := lockRequest(ctx, q, in.BuyerID, in.RequestID, in.ExpectedRevisionID)
		if err != nil {
			return err
		}
		if err := checkDestination(rev); err != nil {
			return err
		}
		if _, err := quote(uitext.LocaleFrom(ctx), rev, model.BuyerCurrency(), in.LowerBoundAmount, in.UpperBoundAmount); err != nil {
			return err
		}
		set, err := q.GetCandidateSetForBuyer(ctx, store.GetCandidateSetForBuyerParams{ID: in.CandidateSetID, RequestID: in.RequestID, BuyerID: in.BuyerID.UUID()})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorCandidateSetNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("rfq：讀取候選集：%w", err)
		}
		effective, err := search.IsEffective(ctx, q, req, in.BuyerID, set.ID)
		if err != nil {
			return err
		}
		if !effective {
			return versionConflict(msgCandidateSetStalePreview, TargetCandidateSet)
		}
		stores, err := resolveStores(ctx, q, in)
		if err != nil {
			return err
		}
		if err := s.checkStores(ctx, in.BuyerID, stores); err != nil {
			return err
		}
		a := store.InsertApprovalParams{
			ID: ids.New[ids.PublicationApprovalID](uuid.NewV7), BuyerID: &in.BuyerID, RequestID: in.RequestID, RequestRevisionID: rev.ID,
			Currency: model.BuyerCurrency(), RangeLowerAmount: in.LowerBoundAmount, RangeUpperAmount: in.UpperBoundAmount, BuyerNote: note, CandidateSetID: in.CandidateSetID,
			ExactMatchRequired: in.ExactMatchRequired, SchemaVersion: rfqhash.SchemaV3, ClientRequestID: in.ClientRequestID, Now: now, ExpiresAt: now.Add(ApprovalTTL), ResponseDeadline: deadline,
		}
		n, err := q.InsertApproval(ctx, a)
		if err != nil {
			return fmt.Errorf("rfq：寫入發布核准：%w", err)
		}
		if n == 0 {
			if out, err = replayApproval(ctx, q, in, note); err != nil || !out.ApprovalID.IsZero() {
				return err
			}
			return fmt.Errorf("rfq：發布核准的冪等鍵衝突卻讀不到列")
		}
		for i, id := range stores {
			if err := q.InsertApprovalRecipient(ctx, store.InsertApprovalRecipientParams{ApprovalID: a.ID, Position: int32(i), StoreID: id}); err != nil { //nolint:gosec // 位置不超過候選數
				return fmt.Errorf("rfq：寫入核准的受眾：%w", err)
			}
		}
		row, err := q.GetApproval(ctx, store.GetApprovalParams{ID: a.ID, RequestID: in.RequestID, BuyerID: &in.BuyerID})
		if err != nil {
			return fmt.Errorf("rfq：讀回發布核准：%w", err)
		}
		out, err = previewOfApproval(ctx, q, in.BuyerID, row)
		return err
	})
	return out, err
}

func checkInput(l uitext.Locale, in PreviewPublicationInput) (string, error) {
	if err := checkRange(l, in.LowerBoundAmount, in.UpperBoundAmount); err != nil {
		return "", err
	}
	note := trimtext.Trim(in.BuyerNote)
	if utf8.RuneCountInString(note) > MaxBuyerNoteRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorBuyerNoteTooLong(l, proctext.ErrorBuyerNoteTooLongArgs{Max: MaxBuyerNoteRunes})).On("BuyerNote")
	}
	return note, checkAudienceShape(l, in)
}

func DeadlinePassed(deadline, now time.Time) bool { return dateOnly(deadline).Before(twtime.Day(now)) }

func checkAudienceShape(l uitext.Locale, in PreviewPublicationInput) error {
	if in.ResponseDeadline != nil && in.ResponseDeadline.IsZero() {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorDeadlineInvalid(l)).On("ResponseDeadline")
	}
	if in.CandidateSetID.IsZero() {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "candidate_set_id is required").On("CandidateSetID")
	}
	if len(in.SelectedCandidateIDs) == 0 {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorCandidateRequired(l)).On("SelectedCandidateIDs")
	}
	seen := make(map[ids.CandidateID]bool, len(in.SelectedCandidateIDs))
	for i, id := range in.SelectedCandidateIDs {
		if seen[id] {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "candidate is selected more than once").On(apperr.IndexedField("SelectedCandidateIDs", i))
		}
		seen[id] = true
	}
	return nil
}

func resolveStores(ctx context.Context, q *store.Queries, in PreviewPublicationInput) ([]ids.StoreID, error) {
	candidates, err := q.ListCandidates(ctx, store.ListCandidatesParams{CandidateSetID: in.CandidateSetID, BuyerID: in.BuyerID.UUID()})
	if err != nil {
		return nil, fmt.Errorf("rfq：讀取候選：%w", err)
	}
	byID := make(map[ids.CandidateID]ids.StoreID, len(candidates))
	for _, c := range candidates {
		byID[c.ID] = c.StoreID
	}
	out := make([]ids.StoreID, 0, len(in.SelectedCandidateIDs))
	for i, id := range in.SelectedCandidateIDs {
		storeID, ok := byID[id]
		if !ok {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "candidate is not in the candidate set").On(apperr.IndexedField("SelectedCandidateIDs", i))
		}
		out = append(out, storeID)
	}
	return out, nil
}

func replayApproval(ctx context.Context, q *store.Queries, in PreviewPublicationInput, note string) (model.PublicationPreview, error) {
	a, err := q.GetApprovalByClientRequest(ctx, store.GetApprovalByClientRequestParams{BuyerID: &in.BuyerID, ClientRequestID: in.ClientRequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PublicationPreview{}, nil
	}
	if err != nil {
		return model.PublicationPreview{}, fmt.Errorf("rfq：讀取發布核准的冪等鍵：%w", err)
	}
	if a.RequestID != in.RequestID || a.RequestRevisionID != in.ExpectedRevisionID || a.Currency != model.BuyerCurrency() || a.RangeLowerAmount != in.LowerBoundAmount || a.RangeUpperAmount != in.UpperBoundAmount ||
		a.BuyerNote != note || a.ExactMatchRequired != in.ExactMatchRequired || !deadlineOf(in.ResponseDeadline, a.CreatedAt).Equal(dateOnly(a.ResponseDeadline)) || a.CandidateSetID != in.CandidateSetID {
		return model.PublicationPreview{}, idempotencyMismatch()
	}
	c, err := compile(ctx, q, in.BuyerID, a)
	if err != nil {
		return model.PublicationPreview{}, err
	}
	stores, err := resolveStores(ctx, q, in)
	var bad *apperr.Error
	if errors.As(err, &bad) {
		return model.PublicationPreview{}, idempotencyMismatch()
	}
	if err != nil {
		return model.PublicationPreview{}, err
	}
	if !slices.Equal(stores, c.storeIDs) {
		return model.PublicationPreview{}, idempotencyMismatch()
	}
	if err := refimage.Fill(ctx, q, c.payload.ReferenceImages); err != nil {
		return model.PublicationPreview{}, err
	}
	return approvalPreviewOf(a, c), nil
}

func deadlineOf(in *time.Time, at time.Time) time.Time {
	if in == nil {
		return twtime.Day(at).AddDate(0, 0, DefaultResponseDays)
	}
	return dateOnly(*in)
}

func previewOfApproval(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, a store.ProcurementRfqPublicationApproval) (model.PublicationPreview, error) {
	c, err := compile(ctx, q, buyerID, a)
	if err != nil {
		return model.PublicationPreview{}, err
	}
	if err := refimage.Fill(ctx, q, c.payload.ReferenceImages); err != nil {
		return model.PublicationPreview{}, err
	}
	return approvalPreviewOf(a, c), nil
}

func approvalPreviewOf(a store.ProcurementRfqPublicationApproval, c compiled) model.PublicationPreview {
	return model.PublicationPreview{
		ApprovalID: a.ID, ApprovalVersion: a.Version, AudienceHash: c.audienceHash, SellerFacingHash: c.sellerHash, Payload: c.payload,
		ExpiresAt: a.ExpiresAt, RecipientCount: int32(len(c.storeIDs)), //nolint:gosec // 受眾數不超過候選數
	}
}
