package retention

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
)

func (s *Service) PurgeConversation(ctx context.Context, conv store.ProcurementConversation, stillDue func(context.Context) error) error {
	q := store.New(s.db.Conn(ctx))
	if err := s.canceller.CancelAllOfRequest(ctx, conv.BuyerID, conv.RequestID); err != nil {
		return err
	}
	if err := lockForPurge(ctx, q, conv); err != nil {
		return err
	}
	if stillDue != nil {
		if err := stillDue(ctx); err != nil {
			return err
		}
	}
	published, err := q.RequestHasPublication(ctx, conv.RequestID)
	if err != nil {
		return fmt.Errorf("retention：查需求 %s 是否發布過：%w", conv.RequestID, err)
	}
	if err := refimage.DeleteOfRequest(ctx, q, s.media, conv.RequestID, s.now()); err != nil {
		return err
	}
	if _, err := q.DeleteUnexecutedApprovals(ctx, ids.UUIDs([]ids.ProcurementRequestID{conv.RequestID})); err != nil {
		return fmt.Errorf("retention：刪需求 %s 沒執行的發布預覽：%w", conv.RequestID, err)
	}
	if published {
		return s.eraseText(ctx, q, conv)
	}
	return s.deleteRequest(ctx, q, conv.RequestID)
}

func lockForPurge(ctx context.Context, q *store.Queries, conv store.ProcurementConversation) error {
	if _, err := q.LockRequestRevisions(ctx, conv.RequestID); err != nil {
		return fmt.Errorf("retention：鎖需求 %s 的版本：%w", conv.RequestID, err)
	}
	if _, err := q.LockRequestRow(ctx, conv.RequestID); err != nil {
		return fmt.Errorf("retention：鎖需求 %s：%w", conv.RequestID, err)
	}
	if _, err := q.LockConversationRow(ctx, conv.ID); err != nil {
		return fmt.Errorf("retention：鎖對話 %s：%w", conv.ID, err)
	}
	return nil
}

func (s *Service) eraseText(ctx context.Context, q *store.Queries, conv store.ProcurementConversation) error {
	if _, err := q.DeleteRequestRuns(ctx, store.DeleteRequestRunsParams{RequestID: conv.RequestID, Now: s.now()}); err != nil {
		return fmt.Errorf("retention：刪需求 %s 的 run：%w", conv.RequestID, err)
	}
	if _, err := q.DeleteRequestTurns(ctx, conv.RequestID); err != nil {
		return fmt.Errorf("retention：刪需求 %s 的輪次：%w", conv.RequestID, err)
	}
	if err := scrubRevisions(ctx, q, []ids.ProcurementRequestID{conv.RequestID}); err != nil {
		return err
	}
	now := s.now()
	n, err := q.SoftDeleteConversation(ctx, store.SoftDeleteConversationParams{ID: conv.ID, BuyerID: conv.BuyerID, Now: &now})
	if err != nil {
		return fmt.Errorf("retention：清空對話 %s：%w", conv.ID, err)
	}
	if n != 1 {
		return fmt.Errorf("retention：清空對話 %s 影響 %d 列", conv.ID, n)
	}
	return nil
}

func scrubRevisions(ctx context.Context, q *store.Queries, requestIDs []ids.ProcurementRequestID) error {
	if _, err := q.DeleteDeadRevisions(ctx, ids.UUIDs(requestIDs)); err != nil {
		return fmt.Errorf("retention：刪沒送出的需求版本：%w", err)
	}
	if _, err := q.BlankUnsentRevisionText(ctx, ids.UUIDs(requestIDs)); err != nil {
		return fmt.Errorf("retention：清空沒送出版本的文字：%w", err)
	}
	return nil
}

func (s *Service) deleteRequest(ctx context.Context, q *store.Queries, requestID ids.ProcurementRequestID) error {
	if _, err := q.DeleteRequestRuns(ctx, store.DeleteRequestRunsParams{RequestID: requestID, Now: s.now()}); err != nil {
		return fmt.Errorf("retention：刪需求 %s 的 run：%w", requestID, err)
	}
	if _, err := q.DeleteRequestRow(ctx, requestID); err != nil {
		return fmt.Errorf("retention：刪需求 %s：%w", requestID, err)
	}
	return nil
}
