package rfq

import (
	"context"
	"errors"
	"fmt"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/search"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ExecuteInput struct {
	BuyerID            ids.BuyerID
	RequestID          ids.ProcurementRequestID
	ClientRequestID    uuid.UUID
	ApprovalID         ids.PublicationApprovalID
	ExpectedRevisionID ids.RequestRevisionID
	ApprovalVersion    int32
	PayloadHash        string
}

func (s Service) ExecutePublication(ctx context.Context, in ExecuteInput) (model.Publication, error) {
	var out model.Publication
	err := s.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		var err error
		if out, err = replayPublication(ctx, q, in); err != nil || !out.ID.IsZero() {
			return err
		}
		if s.Buyers == nil {
			return errors.New("rfq：Service.Buyers 必填：發布要檢查買家限制")
		}
		if err := s.Buyers.RequireUnrestricted(ctx, in.BuyerID); err != nil {
			return err
		}
		req, rev, err := lockRequest(ctx, q, in.BuyerID, in.RequestID, in.ExpectedRevisionID)
		if err != nil {
			return err
		}
		if err := checkDestination(rev); err != nil {
			return err
		}
		stale := versionConflict("the approval is no longer executable", TargetPublicationApproval)
		approval, err := q.GetApprovalForBuyer(ctx, store.GetApprovalForBuyerParams{ID: in.ApprovalID, BuyerID: &in.BuyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorApprovalNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("rfq：讀取發布核准：%w", err)
		}
		if approval.RequestID != in.RequestID {
			return stale
		}
		now := s.Now()
		claimed, err := q.ClaimApprovalForExecute(ctx, store.ClaimApprovalForExecuteParams{ID: in.ApprovalID, Version: in.ApprovalVersion, BuyerID: &in.BuyerID, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			if out, err = replayPublication(ctx, q, in); err != nil || !out.ID.IsZero() {
				return err
			}
			return stale
		}
		if err != nil {
			return fmt.Errorf("rfq：領取發布核准：%w", err)
		}
		if claimed.RequestRevisionID != rev.ID || DeadlinePassed(claimed.ResponseDeadline, now) {
			return stale
		}
		effective, err := search.IsEffective(ctx, q, req, in.BuyerID, claimed.CandidateSetID)
		if err != nil {
			return err
		}
		if !effective {
			return versionConflict(msgCandidateSetStaleExecute, TargetCandidateSet)
		}
		c, err := compile(ctx, q, in.BuyerID, claimed)
		if err != nil {
			return err
		}
		if c.sellerHash != in.PayloadHash || len(c.storeIDs) == 0 {
			return stale
		}
		if err := s.checkStores(ctx, in.BuyerID, c.storeIDs); err != nil {
			return err
		}
		pub := store.InsertPublicationParams{
			ID: ids.New[ids.RfqPublicationID](uuid.NewV7), BuyerID: &in.BuyerID, RequestID: in.RequestID, RequestRevisionID: rev.ID, ApprovalID: claimed.ID, ApprovalVersion: in.ApprovalVersion,
			SchemaVersion: rfqhash.SchemaV3, ClientRequestID: in.ClientRequestID, Now: now,
		}
		n, err := q.InsertPublication(ctx, pub)
		if err != nil {
			return fmt.Errorf("rfq：寫入發布：%w", err)
		}
		if n == 0 {
			return idempotencyMismatch()
		}
		invites := make([]model.RfqInvite, 0, len(c.storeIDs))
		for i, storeID := range c.storeIDs {
			inv := store.InsertInviteParams{ID: ids.New[ids.PublicationInviteID](uuid.NewV7), PublicationID: pub.ID, Position: int32(i), StoreID: storeID, Now: now} //nolint:gosec // 位置不超過候選數
			if err := q.InsertInvite(ctx, inv); err != nil {
				return fmt.Errorf("rfq：寫入邀請：%w", err)
			}
			invites = append(invites, model.RfqInvite{InviteID: inv.ID, StoreID: storeID})
		}
		if n, err := q.MarkApprovalSucceeded(ctx, store.MarkApprovalSucceededParams{ID: claimed.ID, Version: claimed.Version, Now: now}); err != nil || n != 1 {
			return fmt.Errorf("rfq：收尾發布核准 n=%d：%w", n, err)
		}
		if err := events.Publish(ctx, s.Events, model.RfqPublished{
			PublicationID: pub.ID, RequestID: in.RequestID, ApprovalID: claimed.ID, BuyerID: in.BuyerID, PublishedAt: now, Invites: invites,
		}); err != nil {
			return fmt.Errorf("rfq：發布事件：%w", err)
		}
		row, err := q.GetPublication(ctx, store.GetPublicationParams{ID: pub.ID, BuyerID: &in.BuyerID})
		if err != nil {
			return fmt.Errorf("rfq：讀回發布：%w", err)
		}
		out = publicationOf(row, claimed, c, false)
		return nil
	})
	return out, err
}

func replayPublication(ctx context.Context, q *store.Queries, in ExecuteInput) (model.Publication, error) {
	pub, err := q.GetPublicationByClientRequest(ctx, store.GetPublicationByClientRequestParams{BuyerID: &in.BuyerID, ClientRequestID: in.ClientRequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Publication{}, nil
	}
	if err != nil {
		return model.Publication{}, fmt.Errorf("rfq：讀取發布的冪等鍵：%w", err)
	}
	if pub.RequestID != in.RequestID || pub.ApprovalID != in.ApprovalID || pub.ApprovalVersion != in.ApprovalVersion || pub.RequestRevisionID != in.ExpectedRevisionID {
		return model.Publication{}, idempotencyMismatch()
	}
	approval, err := q.GetApprovalForBuyer(ctx, store.GetApprovalForBuyerParams{ID: pub.ApprovalID, BuyerID: &in.BuyerID})
	if err != nil {
		return model.Publication{}, fmt.Errorf("rfq：讀取發布 %s 的核准：%w", pub.ID, err)
	}
	c, err := compile(ctx, q, in.BuyerID, approval)
	if err != nil {
		return model.Publication{}, err
	}
	if c.sellerHash != in.PayloadHash {
		return model.Publication{}, idempotencyMismatch()
	}
	return publicationOf(pub, approval, c, true), nil
}

func publicationOf(p store.ProcurementRfqPublication, a store.ProcurementRfqPublicationApproval, c compiled, replayed bool) model.Publication {
	return model.Publication{
		ID: p.ID, Version: p.Version, State: p.State, AudienceHash: c.audienceHash, SellerFacingHash: c.sellerHash,
		PublishedAt: p.PublishedAt, Replayed: replayed,
	}
}
