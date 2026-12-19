package project

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const (
	prefixOrder  = "order:"
	prefixRefund = "refund:"
)

type Buyers interface {
	LockNotClosed(ctx context.Context, buyerID int64) error
}

type Stores interface {
	LockNotRetired(ctx context.Context, storeID int64) error
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Deps struct {
	DB     *db.DB
	Buyers Buyers
	Stores Stores
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w：%s", model.ErrInvalidEvent, fmt.Sprintf(format, args...))
}

func checkCommon(key, orderNo string, storeID, buyerID int64) error {
	switch {
	case key == "" || len(key) > model.MaxEventKeyLen:
		return invalid("冪等鍵為空或超過 %d", model.MaxEventKeyLen)
	case orderNo == "" || utf8.RuneCountInString(orderNo) > model.MaxOrderNoLen:
		return invalid("單號為空或超過 %d", model.MaxOrderNoLen)
	case storeID <= 0 || buyerID <= 0:
		return invalid("店家 %d 或買家 %d 不是正整數", storeID, buyerID)
	}
	return nil
}

func (s *Service) RecordOrderCompleted(ctx context.Context, e model.OrderCompleted) (bool, error) {
	if err := checkCommon(e.EventID, e.OrderNo, e.StoreID, e.BuyerID); err != nil {
		return false, err
	}
	if e.Amount < 0 {
		return false, invalid("訂單金額 %d 為負", e.Amount)
	}
	return s.record(ctx, prefixOrder+e.EventID, e.OrderNo, e.StoreID, e.BuyerID, func(old state) step {
		return onOrderCompleted(old, e.Amount)
	}, true)
}

func (s *Service) RecordRefund(ctx context.Context, r model.Refund) (bool, error) {
	if err := checkCommon(r.Key, r.OrderNo, r.StoreID, r.BuyerID); err != nil {
		return false, err
	}
	if !r.Outcome.Valid() {
		return false, invalid("未知的退款結果 %q", r.Outcome)
	}
	if r.Outcome == model.RefundPartial && r.Amount <= 0 {
		return false, invalid("部分退款金額 %d 必須為正", r.Amount)
	}
	return s.record(ctx, prefixRefund+r.Key, r.OrderNo, r.StoreID, r.BuyerID, func(old state) step {
		return onRefund(old, r.Outcome, r.Amount)
	}, false)
}

type skip struct {
	party string
	id    int64
	err   error
}

func isNotFound(err error) bool { return apperr.KindOf(err) == apperr.KindNotFound }

func (s *Service) logSkip(ctx context.Context, k skip, orderNo string) {
	q := store.New(s.d.DB.Conn(ctx))
	var inactive bool
	var qerr error
	if k.party == "買家" {
		inactive, qerr = q.BuyerClosed(ctx, k.id)
	} else {
		inactive, qerr = q.StoreRetired(ctx, k.id)
	}
	switch {
	case qerr != nil:
		s.d.Logger.ErrorContext(ctx, "crm：投影事件的"+k.party+"守門回 NotFound，分辨已停用或不存在的查詢失敗，略過", "party_id", k.id, "order_no", orderNo, "error", qerr)
	case inactive:
		s.d.Logger.InfoContext(ctx, "crm：投影事件的"+k.party+"已停用，略過", "party_id", k.id, "order_no", orderNo)
	default:
		s.d.Logger.ErrorContext(ctx, "crm：投影事件的"+k.party+"不存在，略過", "party_id", k.id, "order_no", orderNo, "error", k.err)
	}
}

func (s *Service) record(ctx context.Context, dedupKey, orderNo string, storeID, buyerID int64, apply func(old state) step, createCustomer bool) (bool, error) {
	recorded := false
	var skipped *skip
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		recorded, skipped = false, nil
		q := s.q(ctx)
		if gerr := s.d.Buyers.LockNotClosed(ctx, buyerID); gerr != nil {
			if !isNotFound(gerr) {
				return gerr
			}
			skipped = &skip{party: "買家", id: buyerID, err: gerr}
			return nil
		}
		if gerr := s.d.Stores.LockNotRetired(ctx, storeID); gerr != nil {
			if !isNotFound(gerr) {
				return gerr
			}
			skipped = &skip{party: "店家", id: storeID, err: gerr}
			return nil
		}
		now := s.d.Now().UTC()
		old, err := q.LockOrderNet(ctx, store.LockOrderNetParams{OrderNo: orderNo, StoreID: storeID, BuyerID: buyerID, Now: now})
		if err != nil {
			return err
		}
		if old.StoreID != storeID || old.BuyerID != buyerID {
			return fmt.Errorf("%w：單 %s 已記錄買家 %d、店家 %d，事件是買家 %d、店家 %d", model.ErrPartiesMismatch, orderNo, old.BuyerID, old.StoreID, buyerID, storeID)
		}
		n, err := q.InsertLedger(ctx, store.InsertLedgerParams{DedupKey: dedupKey, OrderNo: orderNo})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		recorded = true
		st := apply(state{Completed: old.Completed, FullRefunded: old.FullRefunded, Net: old.NetAmount})
		if !st.Changed {
			return nil
		}
		if err := q.SetOrderNet(ctx, store.SetOrderNetParams{Completed: st.Next.Completed, FullRefunded: st.Next.FullRefunded, NetAmount: st.Next.Net, Now: now, OrderNo: orderNo}); err != nil {
			return err
		}
		if createCustomer {
			owner, err := s.d.Stores.Store(ctx, storeID)
			if err != nil {
				return err
			}
			if err := q.UpsertCustomerOnOrder(ctx, store.UpsertCustomerOnOrderParams{StoreID: storeID, BuyerID: buyerID, Delta: st.Delta, Now: now, Currency: owner.Currency}); err != nil {
				return err
			}
		} else if st.Delta != 0 {
			rows, err := q.AddCustomerSpent(ctx, store.AddCustomerSpentParams{Delta: st.Delta, Now: now, StoreID: storeID, BuyerID: buyerID})
			if err != nil {
				return err
			}
			if rows == 0 {
				return errors.New("crm：訂單已完成但客戶列不存在")
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if skipped != nil {
		s.logSkip(ctx, *skipped, orderNo)
		return false, nil
	}
	return recorded, nil
}
