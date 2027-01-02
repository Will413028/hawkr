package charge

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	disputeSweepInterval = 6 * time.Hour
	disputeReadIdle      = 6 * time.Hour
	disputeListWindow    = 3 * 365 * 24 * time.Hour
	disputeMissingWindow = 30 * 24 * time.Hour
	disputeListTimeout   = 2 * time.Minute
	disputeProcessor     = "payment.dispute_sync"
	disputeRoutePrefix   = "dispute/"
)

func disputeRouteKey(externalID string) string { return disputeRoutePrefix + externalID }

func disputeOfRoute(routeKey string) (externalID string, ok bool) {
	return strings.CutPrefix(routeKey, disputeRoutePrefix)
}

func (s *Service) SyncDispute(ctx context.Context, externalID string) (again bool, err error) {
	p := s.d.Provider
	if p == nil {
		return false, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return false, errInTransaction
	}
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := p.GetDispute(callCtx, externalID)
	if err != nil {
		return false, err
	}
	readAt := s.d.Now().UTC()
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	err = s.d.DB.InTx(wctx, func(ctx context.Context) error {
		again = false
		if err := s.applyDispute(ctx, p.Name(), externalID, snap, startedAt, readAt); err != nil {
			return err
		}
		if _, err := s.d.Inbox.MarkRouteProcessed(ctx, p.Name(), disputeRouteKey(externalID), startedAt, disputeProcessor); err != nil {
			return err
		}
		again, err = s.d.Inbox.RoutePending(ctx, p.Name(), disputeRouteKey(externalID))
		return err
	})
	return again, err
}

func (s *Service) applyDispute(ctx context.Context, provider, externalID string, snap DisputeSnapshot, startedAt, readAt time.Time) error {
	q := store.New(s.d.DB.Conn(ctx))
	pay, err := q.PaymentByExternal(ctx, store.PaymentByExternalParams{Provider: provider, ExternalPaymentID: &snap.ExternalPaymentID})
	if errors.Is(err, pgx.ErrNoRows) {
		s.d.Logger.ErrorContext(ctx, "payment.dispute_unmatched", "dispute_id", externalID, "external_payment_id", snap.ExternalPaymentID, "status", string(snap.Status))
		return nil
	}
	if err != nil {
		return err
	}
	pay, err = q.LockPayment(ctx, pay.ID)
	if err != nil {
		return err
	}
	if !snap.Status.Known() {
		s.d.Logger.WarnContext(ctx, "payment.dispute_status_unknown", "dispute_id", externalID, "payment_id", pay.ID.String(), "status", string(snap.Status))
	}
	var closedAt *time.Time
	if snap.Status.Closed() {
		closedAt = &readAt
	}
	params := store.UpsertDisputeParams{
		ID: ids.New[ids.DisputeID](s.d.NewID), Provider: provider, ExternalDisputeID: externalID, PaymentID: pay.ID, ExternalPaymentID: snap.ExternalPaymentID,
		Status: string(snap.Status), OpenedAt: snap.OpenedAt.UTC(),
		ClosedAt: closedAt, FetchedAt: startedAt,
	}
	if snap.Amount > 0 {
		params.Amount, params.Currency = &snap.Amount, &snap.Currency
	}
	debit, unreadable := s.usableDebit(ctx, pay, externalID, snap)
	if unreadable {
		params.DebitUnreadableSince = &readAt
	}
	if debit != nil {
		params.SettlementDebited, params.SettlementCurrency = &debit.Amount, &debit.Currency
	}
	written, err := q.UpsertDispute(ctx, params)
	if err != nil || written == 0 {
		return err
	}
	row, err := q.DisputeByExternal(ctx, store.DisputeByExternalParams{Provider: provider, ExternalDisputeID: externalID})
	if err != nil {
		return err
	}
	state, err := q.DisputeState(ctx, row.ID)
	if err != nil {
		return err
	}
	if model.DisputeOutcome(state.Outcome) != model.DisputeOutcomeLost {
		if err := s.voidDisputeClosures(ctx, q, row); err != nil {
			return err
		}
	}
	if err := s.allocateDispute(ctx, q, pay, row); err != nil {
		return err
	}
	return s.moneyChanged(ctx, q, pay.ID)
}

func (s *Service) usableDebit(ctx context.Context, pay store.PaymentPayment, externalID string, snap DisputeSnapshot) (debit *DisputeDebit, unreadable bool) {
	if snap.DebitErr != nil {
		s.d.Logger.ErrorContext(ctx, "payment.dispute_debit_unparseable", "dispute_id", externalID, "payment_id", pay.ID.String(), "error", snap.DebitErr)
		return nil, true
	}
	if snap.Debit != nil && pay.SettlementCurrency != nil && snap.Debit.Currency != *pay.SettlementCurrency {
		s.d.Logger.ErrorContext(ctx, "payment.dispute_currency_mismatch", "dispute_id", externalID, "payment_id", pay.ID.String(), "debit_currency", snap.Debit.Currency, "settlement_currency", *pay.SettlementCurrency)
		return nil, true
	}
	return snap.Debit, false
}

func (s *Service) SweepDisputes(ctx context.Context) (queued int, err error) {
	p := s.d.Provider
	if p == nil {
		return 0, nil
	}
	if _, ok := db.TxFrom(ctx); ok {
		return 0, errInTransaction
	}
	seen := map[string]bool{}
	queue := func(externalID string) error {
		if seen[externalID] {
			return nil
		}
		if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueueDisputeSync(ctx, s.d.Jobs, externalID) }); err != nil {
			return err
		}
		seen[externalID] = true
		queued++
		return nil
	}
	now := s.d.Now().UTC()
	after := ""
	for {
		ids, err := store.New(s.d.DB.Conn(ctx)).StaleOpenDisputeIDs(ctx, store.StaleOpenDisputeIDsParams{Provider: p.Name(), ReadBefore: now.Add(-disputeReadIdle), AfterID: after, Batch: sweepBatch})
		if err != nil {
			return queued, err
		}
		for _, id := range ids {
			if err := queue(id); err != nil {
				return queued, err
			}
			after = id
		}
		if len(ids) < sweepBatch {
			break
		}
	}
	route := ""
	for {
		routes, err := s.d.Inbox.StaleRoutes(ctx, p.Name(), now.Add(-eventGrace), route, sweepBatch)
		if err != nil {
			return queued, err
		}
		for _, r := range routes {
			if id, ok := disputeOfRoute(r); ok {
				if err := queue(id); err != nil {
					return queued, err
				}
			}
		}
		if len(routes) < sweepBatch {
			break
		}
		route = routes[len(routes)-1]
	}
	callCtx, cancel := context.WithTimeout(ctx, disputeListTimeout)
	defer cancel()
	listed, err := p.ListDisputes(callCtx, now.Add(-disputeListWindow))
	if err != nil {
		return queued, err
	}
	ids := make([]string, len(listed))
	for i, d := range listed {
		ids[i] = d.ExternalID
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).DisputeStatusesByExternal(ctx, store.DisputeStatusesByExternalParams{Provider: p.Name(), ExternalDisputeIds: ids})
	if err != nil {
		return queued, err
	}
	stored := make(map[string]store.DisputeStatusesByExternalRow, len(rows))
	for _, r := range rows {
		stored[r.ExternalDisputeID] = r
	}
	for _, d := range listed {
		status, ok := stored[d.ExternalID]
		if ok && status.Status == string(d.Status) && sameDebit(status.SettlementDebited, d.Debit) || !ok && d.OpenedAt.Before(now.Add(-disputeMissingWindow)) {
			continue
		}
		if err := queue(d.ExternalID); err != nil {
			return queued, err
		}
	}
	return queued, nil
}

func sameDebit(stored *int64, listed *DisputeDebit) bool {
	if stored == nil || listed == nil {
		return stored == nil && listed == nil
	}
	return *stored == listed.Amount
}

func (s *Service) DisputesByOrderNos(ctx context.Context, orderNos []string) ([]model.OrderDisputes, error) {
	keys, err := batchKeys(orderNos, "order numbers")
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).DisputesByOrderNos(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]model.OrderDisputes, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.OrderDisputes{OrderNo: r.OrderNo, HasOpen: r.HasOpen, LastClosedAt: r.LastClosedAt})
	}
	return out, nil
}
