package governance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Accounts interface {
	Account(context.Context, ids.AccountID) (identity.Account, error)
	LockAccount(context.Context, ids.AccountID) (bool, error)
}

const ConflictTargetAuthorityOrder = "authority_order"

func errAuthorityOrderVersion() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "authority order was modified").WithMetadata(ConflictTargetKey, ConflictTargetAuthorityOrder)
}

func errAuthorityOrderNotFound() error {
	m, _ := uitext.For(uitext.ZhTW).CommonError("NOT_FOUND")
	return apperr.ForUser(apperr.KindNotFound, m)
}

func authorityBlocked(blocks []sanction.AuthorityOrderBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text())
}

func targetField(i int, name string) string {
	return fmt.Sprintf("Targets[%d].%s", i, name)
}

func ptrTime(t time.Time) *time.Time { return &t }

func toAuthorityOrder(row store.ModerationAuthorityOrder) sanction.AuthorityOrder {
	o := sanction.AuthorityOrder{
		ID: row.ID, Agency: row.Agency, DocumentNo: row.DocumentNo, ReceivedAt: row.ReceivedAt, Kind: sanction.AuthorityOrderKind(row.Kind),
		Summary: row.Summary, DueAt: row.DueAt, HoldUntil: row.HoldUntil, RegisteredAt: row.RegisteredAt, RegisteredByAdminID: row.RegisteredByAdminID,
		Version: row.Version,
	}
	if row.CompletedAt != nil && row.CompletedByAdminID != nil && row.ResolutionSummary != nil {
		o.Completed = &sanction.AuthorityCompletion{At: *row.CompletedAt, AdminID: *row.CompletedByAdminID, Summary: *row.ResolutionSummary}
	}
	if row.RevokedAt != nil && row.RevokedByAdminID != nil && row.RevokeReason != nil {
		o.Revoked = &sanction.AuthorityRevocation{At: *row.RevokedAt, AdminID: *row.RevokedByAdminID, Reason: *row.RevokeReason}
	}
	return o
}

func toAuthorityTarget(row store.AuthorityOrderTargetsRow) sanction.AuthorityOrderTarget {
	t := sanction.AuthorityOrderTarget{
		Position: int(row.Position), AccountID: row.AccountID, StoreID: row.StoreID, ProductIDs: make([]string, len(row.ProductIds)), ClearingStarted: row.ClearingStarted,
	}
	for i, id := range row.ProductIds {
		t.ProductIDs[i] = id.String()
	}
	if t.ProductIDs == nil {
		t.ProductIDs = []string{}
	}
	if row.Notice != nil && row.NoticeRecordedAt != nil && row.NoticeRecordedByAdminID != nil {
		t.Notice = &sanction.AuthorityNotice{
			Kind: sanction.AuthorityNoticeKind(*row.Notice), NotifiedAt: row.NotifiedAt, Note: deref(row.NoticeNote), RecheckOn: row.RecheckOn,
			RecordedAt: *row.NoticeRecordedAt, RecordedByAdminID: *row.NoticeRecordedByAdminID,
		}
	}
	return t
}

func readAuthorityOrders(ctx context.Context, q *store.Queries, rows []store.ModerationAuthorityOrder, withExtensions bool, now time.Time) ([]sanction.AdminAuthorityOrder, error) {
	out := make([]sanction.AdminAuthorityOrder, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	idList := make([]ids.AuthorityOrderID, len(rows))
	index := make(map[ids.AuthorityOrderID]int, len(rows))
	for i, r := range rows {
		idList[i] = r.ID
		index[r.ID] = i
		out[i].AuthorityOrder = toAuthorityOrder(r)
	}
	targets, err := q.AuthorityOrderTargets(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		o := &out[index[t.OrderID]]
		o.Targets = append(o.Targets, toAuthorityTarget(t))
	}
	stores, err := q.AuthorityTargetStores(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	for _, st := range stores {
		o := &out[index[st.OrderID]]
		t := &o.Targets[st.Position]
		ts := sanction.AuthorityTargetStore{
			StoreID: st.StoreID, StoreName: st.StoreName, PurgedAt: st.PiiPurgedAt, Coverage: o.StoreCoverageOf(st.PiiPurgedAt, st.PurgedAtRegistration, now),
			Target: seller.TerminationTarget{Closed: st.Closed, LatestOfAccount: st.LatestOfAccount},
		}
		ts.CanCreateMeasure, ts.CanCreateTermination = o.CanCreateMeasureOn(ts), o.CanCreateTerminationOn(ts)
		t.Stores = append(t.Stores, ts)
	}
	missing, err := q.AuthorityOrderMissingEvidence(ctx, ids.UUIDs(idList))
	if err != nil {
		return nil, err
	}
	for _, m := range missing {
		o := &out[index[m.OrderID]]
		o.MissingEvidenceProductIDs = append(o.MissingEvidenceProductIDs, m.ProductID.String())
	}
	if withExtensions {
		extensions, err := q.AuthorityHoldExtensions(ctx, ids.UUIDs(idList))
		if err != nil {
			return nil, err
		}
		for _, e := range extensions {
			o := &out[index[e.OrderID]]
			o.HoldExtensions = append(o.HoldExtensions, sanction.AuthorityHoldExtension{
				From: e.FromUntil, To: e.ToUntil, Cause: sanction.HoldExtensionCause(e.Cause), Reason: deref(e.Reason), AdminID: e.AdminID, CreatedAt: e.CreatedAt,
			})
		}
	}
	deadlines, err := q.ReviewAuthorityOrderByIDs(ctx, store.ReviewAuthorityOrderByIDsParams{At: now, Ids: ids.UUIDs(idList)})
	if err != nil {
		return nil, err
	}
	for _, d := range deadlines {
		out[index[ids.From[ids.AuthorityOrderID](d.AuthorityOrderID)]].Deadline = &seller.Deadline{Start: d.StartAt, Due: d.DueAt}
	}
	for i := range out {
		o := &out[i]
		for j := range o.Targets {
			o.Targets[j].NoSellerData = len(o.Targets[j].Stores) == 0
		}
		o.Availability = o.AuthorityOrder.Availability()
		o.HoldActive = o.AuthorityOrder.HoldActive(now)
	}
	return out, nil
}

func readAuthorityOrder(ctx context.Context, q *store.Queries, id ids.AuthorityOrderID, now time.Time) (sanction.AdminAuthorityOrder, error) {
	row, err := q.AuthorityOrderByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.AdminAuthorityOrder{}, errAuthorityOrderNotFound()
	}
	if err != nil {
		return sanction.AdminAuthorityOrder{}, err
	}
	views, err := readAuthorityOrders(ctx, q, []store.ModerationAuthorityOrder{row}, true, now)
	if err != nil {
		return sanction.AdminAuthorityOrder{}, err
	}
	return views[0], nil
}

func authorityRequestHash(in sanction.CreateAuthorityOrderInput, agency, documentNo, summary string, targets []sanction.AuthorityTargetInput, due *time.Time) []byte {
	h := sha256.New()
	put := func(parts ...string) {
		for _, p := range parts {
			_, _ = fmt.Fprintf(h, "%d:%s|", len(p), p)
		}
	}
	at := "-"
	if due != nil {
		at = due.UTC().Format(time.RFC3339Nano)
	}
	put(agency, documentNo, in.ReceivedAt.UTC().Format(time.RFC3339Nano), string(in.Kind), summary, at, strconv.Itoa(len(targets)))
	for _, t := range targets {
		storeID := "-"
		if t.StoreID != nil {
			storeID = t.StoreID.String()
		}
		put(t.AccountID.String(), storeID, strconv.Itoa(len(t.ProductIDs)))
		put(t.ProductIDs...)
	}
	return h.Sum(nil)
}

func validateTargets(in []sanction.AuthorityTargetInput) ([]sanction.AuthorityTargetInput, error) {
	if n := len(in); n < 1 || n > sanction.MaxAuthorityTargets {
		return nil, invalidOn("Targets", text.AuthorityOrderTargetsCount())
	}
	out := make([]sanction.AuthorityTargetInput, len(in))
	type key struct {
		account ids.AccountID
		store   ids.StoreID
		whole   bool
	}
	seen := make(map[key]bool, len(in))
	whole := make(map[ids.AccountID]bool, len(in))
	withStore := make(map[ids.AccountID]bool, len(in))
	for i, t := range in {
		if t.AccountID.IsZero() {
			return nil, invalidOn(targetField(i, "AccountID"), text.AuthorityOrderAccountNotFound())
		}
		k := key{account: t.AccountID}
		if t.StoreID != nil {
			if t.StoreID.IsZero() {
				return nil, invalidOn(targetField(i, "StoreID"), text.AuthorityOrderTargetStoreMismatch())
			}
			k.store = *t.StoreID
			withStore[t.AccountID] = true
		} else {
			k.whole = true
			whole[t.AccountID] = true
		}
		if seen[k] {
			return nil, invalidOn(targetField(i, "AccountID"), text.AuthorityOrderTargetDuplicate())
		}
		seen[k] = true
		products := make([]string, 0, len(t.ProductIDs))
		for _, p := range t.ProductIDs {
			if p = strings.TrimSpace(p); p != "" {
				id, err := uuid.Parse(p)
				if err != nil {
					return nil, invalidOn(targetField(i, "ProductIDs"), text.AuthorityOrderProductIdInvalid())
				}
				canonical := id.String()
				if !slices.Contains(products, canonical) {
					products = append(products, canonical)
				}
			}
		}
		if len(products) > sanction.MaxAuthorityTargetProducts {
			return nil, invalidOn(targetField(i, "ProductIDs"), text.AuthorityOrderProductsCount())
		}
		out[i] = sanction.AuthorityTargetInput{AccountID: t.AccountID, StoreID: t.StoreID, ProductIDs: products}
	}
	for i, t := range out {
		if t.StoreID != nil && whole[t.AccountID] {
			return nil, invalidOn(targetField(i, "StoreID"), text.AuthorityOrderTargetOverlap())
		}
	}
	return out, nil
}

func distinctAccounts(targets []sanction.AuthorityTargetInput) []ids.AccountID {
	matched := make([]ids.AccountID, 0, len(targets))
	for _, t := range targets {
		matched = append(matched, t.AccountID)
	}
	slices.SortFunc(matched, ids.AccountID.Compare)
	return slices.Compact(matched)
}

func (s *Service) CreateAuthorityOrder(ctx context.Context, in sanction.CreateAuthorityOrderInput) (sanction.CreateAuthorityOrderResult, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.CreateAuthorityOrderResult{}, err
	}
	agency := strings.TrimSpace(in.Agency)
	if n := utf8.RuneCountInString(agency); n == 0 || n > sanction.AuthorityAgencyMaxRunes {
		return sanction.CreateAuthorityOrderResult{}, invalidOn("Agency", text.AuthorityOrderAgencyLength())
	}
	documentNo := strings.TrimSpace(in.DocumentNo)
	if n := utf8.RuneCountInString(documentNo); n == 0 || n > sanction.AuthorityDocumentNoMaxRunes {
		return sanction.CreateAuthorityOrderResult{}, invalidOn("DocumentNo", text.AuthorityOrderDocumentNoLength())
	}
	summary := strings.TrimSpace(in.Summary)
	if n := utf8.RuneCountInString(summary); n == 0 || n > sanction.AuthoritySummaryMaxRunes {
		return sanction.CreateAuthorityOrderResult{}, invalidOn("Summary", text.AuthorityOrderSummaryLength())
	}
	if !slices.Contains(sanction.AuthorityOrderKindValues(), in.Kind) {
		return sanction.CreateAuthorityOrderResult{}, invalidOn("Kind", text.AuthorityOrderKindRequired())
	}
	if in.ReceivedAt.IsZero() {
		return sanction.CreateAuthorityOrderResult{}, invalidOn("ReceivedAt", text.AuthorityOrderReceiveTimeRange())
	}
	receivedAt := in.ReceivedAt.UTC().Truncate(time.Microsecond)
	in.ReceivedAt = receivedAt
	dueAt := receivedAt.Add(sanction.DefaultAuthorityDue(in.Kind))
	var due *time.Time
	if in.DueAt != nil {
		t := in.DueAt.UTC().Truncate(time.Microsecond)
		due, dueAt = &t, t
		if d := dueAt.Sub(receivedAt); d < sanction.AuthorityDueMin || d > sanction.AuthorityDueMax {
			return sanction.CreateAuthorityOrderResult{}, invalidOn("DueAt", text.AuthorityOrderDueRange())
		}
	}
	targets, err := validateTargets(in.Targets)
	if err != nil {
		return sanction.CreateAuthorityOrderResult{}, err
	}
	var hash []byte
	if in.RequestID != nil {
		hash = authorityRequestHash(in, agency, documentNo, summary, targets, due)
	}
	for i, t := range targets {
		if i > 0 && slices.ContainsFunc(targets[:i], func(p sanction.AuthorityTargetInput) bool { return p.AccountID == t.AccountID }) {
			continue
		}
		if _, err := s.d.Identity.Account(ctx, t.AccountID); err != nil {
			if apperr.KindOf(err) == apperr.KindNotFound {
				return sanction.CreateAuthorityOrderResult{}, invalidOn(targetField(i, "AccountID"), text.AuthorityOrderAccountNotFound())
			}
			return sanction.CreateAuthorityOrderResult{}, err
		}
	}
	var result sanction.CreateAuthorityOrderResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if replayed, ok, err := s.replayAuthorityOrder(ctx, q, in.AdminID, in.RequestID, hash); err != nil || ok {
			result = replayed
			return err
		}
		if err := s.lockAccountsAndStores(ctx, q, distinctAccounts(targets)); err != nil {
			return err
		}
		if replayed, ok, err := s.replayAuthorityOrder(ctx, q, in.AdminID, in.RequestID, hash); err != nil || ok {
			result = replayed
			return err
		}
		now := s.now()
		if receivedAt.After(now) || receivedAt.Before(now.Add(-sanction.AuthorityReceiveLookback)) {
			return invalidOn("ReceivedAt", text.AuthorityOrderReceiveTimeRange())
		}
		for i, t := range targets {
			if t.StoreID == nil {
				continue
			}
			row, err := s.d.Stores.StoreStanding(ctx, *t.StoreID)
			if apperr.KindOf(err) == apperr.KindNotFound || (err == nil && row.AccountID != t.AccountID) {
				return invalidOn(targetField(i, "StoreID"), text.AuthorityOrderTargetStoreMismatch())
			}
			if err != nil {
				return err
			}
		}
		row, err := q.InsertAuthorityOrder(ctx, store.InsertAuthorityOrderParams{
			ID: ids.New[ids.AuthorityOrderID](uuid.NewV7), Agency: agency, DocumentNo: documentNo, ReceivedAt: receivedAt, Kind: string(in.Kind), Summary: summary, DueAt: dueAt,
			HoldUntil: sanction.DefaultHoldUntil(receivedAt), Now: now, AdminID: in.AdminID, RequestID: in.RequestID, RequestHash: hash,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			replayed, ok, rerr := s.replayAuthorityOrder(ctx, q, in.AdminID, in.RequestID, hash)
			if rerr != nil {
				return rerr
			}
			if !ok {
				return fmt.Errorf("seller：來函的 request_id %s 衝突，卻查不到原本那一份", in.RequestID)
			}
			result = replayed
			return nil
		}
		if err != nil {
			return err
		}
		for i, t := range targets {
			productIDs, err := uuidIDs(t.ProductIDs)
			if err != nil {
				return err
			}
			if err := q.InsertAuthorityOrderTarget(ctx, store.InsertAuthorityOrderTargetParams{
				OrderID: row.ID, Position: int16(i), AccountID: t.AccountID, StoreID: t.StoreID, ProductIds: ids.UUIDs(productIDs),
			}); err != nil {
				return err
			}
			if len(t.ProductIDs) > 0 {
				if err := s.d.Evidence.CaptureOrderEvidence(ctx, contentaction.OrderCapture{
					AuthorityOrderID: row.ID, AccountID: t.AccountID, StoreID: t.StoreID, ProductIDs: productIDs, HoldUntil: row.HoldUntil,
				}); err != nil {
					return &sanction.AuthorityOrderTargetEventError{TargetPosition: i, Err: err}
				}
			}
		}
		if err := q.InsertAuthorityOrderPrepurgedStores(ctx, row.ID); err != nil {
			return err
		}
		var erased []ids.AccountID
		for _, accountID := range distinctAccounts(targets) {
			account, err := s.d.Identity.Account(ctx, accountID)
			if err != nil {
				return err
			}
			if account.Erasable {
				erased = append(erased, accountID)
			}
		}
		if err := q.InsertAuthorityOrderPrepurgedAccounts(ctx, store.InsertAuthorityOrderPrepurgedAccountsParams{OrderID: row.ID.UUID(), AccountIds: ids.UUIDs(erased)}); err != nil {
			return err
		}
		held := make([]retain.OrderTarget, len(targets))
		for i, t := range targets {
			held[i] = retain.OrderTarget{AccountID: t.AccountID, StoreID: t.StoreID}
		}
		if err := s.retain.OrderRegistered(ctx, row.ID, held, row.HoldUntil); err != nil {
			return err
		}
		if err := s.auditOrder(ctx, in.AdminID, in.Action, row.ID, map[string]any{"kind": string(in.Kind)}); err != nil {
			return err
		}
		view, err := readAuthorityOrder(ctx, q, row.ID, now)
		result = sanction.CreateAuthorityOrderResult{Order: view}
		return err
	})
	return result, err
}

func uuidIDs(idList []string) ([]ids.ProductID, error) {
	out := make([]ids.ProductID, len(idList))
	for i, id := range idList {
		parsed, err := ids.Parse[ids.ProductID](id)
		if err != nil {
			return nil, fmt.Errorf("seller: invalid product id %q after target validation: %w", id, err)
		}
		out[i] = parsed
	}
	return out, nil
}

func (s *Service) replayAuthorityOrder(ctx context.Context, q *store.Queries, adminID ids.AdminID, requestID *uuid.UUID, hash []byte) (sanction.CreateAuthorityOrderResult, bool, error) {
	if requestID == nil {
		return sanction.CreateAuthorityOrderResult{}, false, nil
	}
	row, err := q.AuthorityOrderByRequest(ctx, store.AuthorityOrderByRequestParams{AdminID: adminID, RequestID: requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.CreateAuthorityOrderResult{}, false, nil
	}
	if err != nil {
		return sanction.CreateAuthorityOrderResult{}, false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return sanction.CreateAuthorityOrderResult{}, false, invalidOn("RequestID", text.InquiryRequestIdReused())
	}
	view, err := readAuthorityOrder(ctx, q, row.ID, s.now())
	return sanction.CreateAuthorityOrderResult{Order: view, Replayed: true}, true, err
}

func (s *Service) lockOrderParties(ctx context.Context, q *store.Queries, id ids.AuthorityOrderID) error {
	targets, err := q.AuthorityOrderTargets(ctx, []uuid.UUID{id.UUID()})
	if err != nil {
		return err
	}
	accounts := make([]ids.AccountID, len(targets))
	for i, t := range targets {
		accounts[i] = t.AccountID
	}
	return s.lockAccountsAndStores(ctx, q, accounts)
}

func (s *Service) lockedAuthorityOrder(ctx context.Context, q *store.Queries, id ids.AuthorityOrderID, expected int64) (sanction.AuthorityOrder, error) {
	row, err := q.LockAuthorityOrder(ctx, id)
	return authorityOrderAtVersion(ctx, q, row, err, expected)
}

func (s *Service) authorityOrderAt(ctx context.Context, q *store.Queries, id ids.AuthorityOrderID, expected int64) (sanction.AuthorityOrder, error) {
	row, err := q.AuthorityOrderByID(ctx, id)
	return authorityOrderAtVersion(ctx, q, row, err, expected)
}

func authorityOrderAtVersion(ctx context.Context, q *store.Queries, row store.ModerationAuthorityOrder, err error, expected int64) (sanction.AuthorityOrder, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.AuthorityOrder{}, errAuthorityOrderNotFound()
	}
	if err != nil {
		return sanction.AuthorityOrder{}, err
	}
	if row.Version != expected {
		return sanction.AuthorityOrder{}, errAuthorityOrderVersion()
	}
	targets, err := q.AuthorityOrderTargets(ctx, []uuid.UUID{row.ID.UUID()})
	if err != nil {
		return sanction.AuthorityOrder{}, err
	}
	order := toAuthorityOrder(row)
	for _, t := range targets {
		order.Targets = append(order.Targets, toAuthorityTarget(t))
	}
	return order, nil
}

func (s *Service) lockAccountsAndStores(ctx context.Context, q *store.Queries, accountIDs []ids.AccountID) error {
	matched := slices.Clone(accountIDs)
	slices.SortFunc(matched, ids.AccountID.Compare)
	for _, id := range slices.Compact(matched) {
		if _, err := s.d.Identity.LockAccount(ctx, id); err != nil {
			return err
		}
	}
	return s.d.Stores.LockAccountStores(ctx, accountIDs)
}

func (s *Service) holdExtended(ctx context.Context, order sanction.AuthorityOrder, until time.Time) error {
	var productIDs []ids.ProductID
	for _, t := range order.Targets {
		idList, err := uuidIDs(t.ProductIDs)
		if err != nil {
			return err
		}
		productIDs = append(productIDs, idList...)
	}
	slices.SortFunc(productIDs, ids.ProductID.Compare)
	missing, err := s.d.Evidence.ExtendOrderEvidence(ctx, contentaction.OrderHold{AuthorityOrderID: order.ID, HoldUntil: until, ProductIDs: slices.Compact(productIDs)})
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		if err := s.RecordAuthorityOrderMissingEvidence(ctx, order.ID, missing); err != nil {
			return err
		}
	}
	return s.retain.OrderExtended(ctx, order.ID, until)
}

type noticeValue struct {
	kind       sanction.AuthorityNoticeKind
	notifiedAt *time.Time
	note       *string
	recheckOn  *time.Time
}

func validateNotice(order sanction.AuthorityOrder, target sanction.AuthorityOrderTarget, in sanction.AuthorityNoticeInput, allowed []sanction.AuthorityNoticeKind, now time.Time, derived []store.AuthorityOrderMeasureTargetsRow, field string) (noticeValue, error) {
	if !slices.Contains(allowed, in.Kind) {
		return noticeValue{}, invalidOn(field+".Kind", text.AuthorityOrderTargetNoticeRequired())
	}
	v := noticeValue{kind: in.Kind}
	if note := strings.TrimSpace(in.Note); note != "" {
		if utf8.RuneCountInString(note) > sanction.AuthorityNoteMaxRunes {
			return noticeValue{}, invalidOn(field+".Note", text.AuthorityOrderNoticeNoteLength())
		}
		v.note = &note
	}
	switch in.Kind {
	case sanction.AuthorityNoticeNotified:
		if in.NotifiedAt == nil || in.NotifiedAt.IsZero() {
			return noticeValue{}, invalidOn(field+".NotifiedAt", text.AuthorityOrderNotifyTimeRange())
		}
		at := in.NotifiedAt.UTC().Truncate(time.Microsecond)
		if at.Before(order.ReceivedAt) || at.After(now) {
			return noticeValue{}, invalidOn(field+".NotifiedAt", text.AuthorityOrderNotifyTimeRange())
		}
		v.notifiedAt = &at
	case sanction.AuthorityNoticeWithheld:
		if in.RecheckOn == nil || in.RecheckOn.IsZero() {
			return noticeValue{}, invalidOn(field+".RecheckOn", text.AuthorityOrderRecheckDateRequired())
		}
		day := civilDay(*in.RecheckOn)
		v.recheckOn = &day
	case sanction.AuthorityNoticeMeasure:
		named := slices.ContainsFunc(derived, func(d store.AuthorityOrderMeasureTargetsRow) bool { return target.Names(d.AccountID, *d.StoreID) })
		if !order.Kind.MeasureCanNotify() || !named {
			return noticeValue{}, invalidOn(field+".Kind", text.AuthorityOrderMeasureIsNoticeInvalid())
		}
	}
	return v, nil
}

func (s *Service) CompleteAuthorityOrder(ctx context.Context, in sanction.CompleteAuthorityOrderInput) (sanction.AdminAuthorityOrder, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.AdminAuthorityOrder{}, err
	}
	summary := strings.TrimSpace(in.ResolutionSummary)
	if n := utf8.RuneCountInString(summary); n == 0 || n > sanction.AuthoritySummaryMaxRunes {
		return sanction.AdminAuthorityOrder{}, invalidOn("ResolutionSummary", text.AuthorityOrderResolutionLength())
	}
	var result sanction.AdminAuthorityOrder
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		order, err := s.authorityOrderAt(ctx, q, in.ID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		if err := authorityBlocked(order.Availability().Complete); err != nil {
			return err
		}
		now := s.now()
		hold := order.HoldUntil
		var extended bool
		switch {
		case order.Kind != sanction.AuthorityDataRequest && in.ProvideTime != nil:
			return invalidOn("ProvideTime", text.AuthorityOrderProvideTimeNotDataRequest())
		case order.Kind == sanction.AuthorityDataRequest:
			provide := now
			if in.ProvideTime != nil {
				provide = in.ProvideTime.UTC().Truncate(time.Microsecond)
			}
			if provide.Before(order.ReceivedAt) || provide.After(now) {
				return invalidOn("ProvideTime", text.AuthorityOrderProvideTimeRange())
			}
			hold, extended = sanction.HoldAfterProvision(order.HoldUntil, provide)
		}
		notices, err := s.targetNotices(ctx, q, order, in.TargetNotices, now)
		if err != nil {
			return err
		}
		if extended {
			if err := s.holdExtended(ctx, order, hold); err != nil {
				return err
			}
		}
		if _, err := q.CompleteAuthorityOrder(ctx, store.CompleteAuthorityOrderParams{
			ID: in.ID, ExpectedVersion: order.Version, Now: now, AdminID: in.AdminID.UUID(), ResolutionSummary: summary, HoldUntil: hold,
		}); errors.Is(err, pgx.ErrNoRows) {
			return errAuthorityOrderVersion()
		} else if err != nil {
			return err
		}
		for position, v := range notices {
			n, err := q.SetAuthorityTargetNotice(ctx, store.SetAuthorityTargetNoticeParams{
				OrderID: in.ID, Position: int16(position), Notice: string(v.kind), NotifiedAt: v.notifiedAt, NoticeNote: v.note, RecheckOn: v.recheckOn,
				Now: ptrTime(now), AdminID: &in.AdminID,
			})
			if err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("seller：來函 %s 的對象 %d 已有告知，完成卻沒有擋下", in.ID, position)
			}
		}
		if extended {
			if err := q.InsertAuthorityHoldExtension(ctx, store.InsertAuthorityHoldExtensionParams{
				OrderID: in.ID.UUID(), FromUntil: order.HoldUntil, ToUntil: hold, Cause: string(sanction.HoldExtensionDataProvided), AdminID: in.AdminID.UUID(), Now: now,
			}); err != nil {
				return err
			}
		}
		if err := s.auditOrder(ctx, in.AdminID, in.Action, in.ID, nil); err != nil {
			return err
		}
		result, err = readAuthorityOrder(ctx, q, in.ID, now)
		return err
	})
	return result, err
}

func (s *Service) targetNotices(ctx context.Context, q *store.Queries, order sanction.AuthorityOrder, in []sanction.TargetNoticeInput, now time.Time) ([]noticeValue, error) {
	if len(in) != len(order.Targets) {
		return nil, invalidOn("TargetNotices", text.AuthorityOrderTargetNoticeRequired())
	}
	byPosition := make([]*sanction.AuthorityNoticeInput, len(order.Targets))
	for i, n := range in {
		if n.Position < 0 || n.Position >= len(order.Targets) || byPosition[n.Position] != nil {
			return nil, invalidOn(apperr.IndexedField("TargetNotices", i), text.AuthorityOrderTargetNoticeRequired())
		}
		byPosition[n.Position] = &in[i].Notice
	}
	var derived []store.AuthorityOrderMeasureTargetsRow
	if slices.ContainsFunc(in, func(n sanction.TargetNoticeInput) bool { return n.Notice.Kind == sanction.AuthorityNoticeMeasure }) {
		var err error
		if derived, err = q.AuthorityOrderMeasureTargets(ctx, &order.ID); err != nil {
			return nil, err
		}
	}
	out := make([]noticeValue, len(order.Targets))
	for position, n := range byPosition {
		i := slices.IndexFunc(in, func(x sanction.TargetNoticeInput) bool { return x.Position == position })
		v, err := validateNotice(order, order.Targets[position], *n, sanction.AuthorityNoticeKindValues(), now, derived, apperr.IndexedField("TargetNotices", i)+".Notice")
		if err != nil {
			return nil, err
		}
		out[position] = v
	}
	return out, nil
}

func (s *Service) ExtendAuthorityOrderHold(ctx context.Context, in sanction.ExtendAuthorityOrderHoldInput) (sanction.AdminAuthorityOrder, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.AdminAuthorityOrder{}, err
	}
	reason := trimtext.Trim(in.Reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > sanction.AuthorityNoteMaxRunes {
		return sanction.AdminAuthorityOrder{}, invalidOn("Reason", text.AuthorityOrderHoldReasonLength())
	}
	to := in.HoldUntil.UTC().Truncate(time.Microsecond)
	var result sanction.AdminAuthorityOrder
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		order, err := s.authorityOrderAt(ctx, q, in.ID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		if err := authorityBlocked(order.Availability().ExtendHold); err != nil {
			return err
		}
		if !to.After(order.HoldUntil) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.AuthorityOrderHoldNotLater())
		}
		now := s.now()
		if err := s.holdExtended(ctx, order, to); err != nil {
			return err
		}
		if _, err := q.ExtendAuthorityOrderHold(ctx, store.ExtendAuthorityOrderHoldParams{ID: in.ID, ExpectedVersion: order.Version, HoldUntil: to}); errors.Is(err, pgx.ErrNoRows) {
			return errAuthorityOrderVersion()
		} else if err != nil {
			return err
		}
		if err := q.InsertAuthorityHoldExtension(ctx, store.InsertAuthorityHoldExtensionParams{
			OrderID: in.ID.UUID(), FromUntil: order.HoldUntil, ToUntil: to, Cause: string(sanction.HoldExtensionAdmin), Reason: &reason, AdminID: in.AdminID.UUID(), Now: now,
		}); err != nil {
			return err
		}
		if err := s.auditOrder(ctx, in.AdminID, in.Action, in.ID, map[string]any{"hold_until": to.Format(time.RFC3339)}); err != nil {
			return err
		}
		result, err = readAuthorityOrder(ctx, q, in.ID, now)
		return err
	})
	return result, err
}

func (s *Service) RecordAuthorityTargetNotice(ctx context.Context, in sanction.RecordAuthorityTargetNoticeInput) (sanction.AdminAuthorityOrder, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.AdminAuthorityOrder{}, err
	}
	var result sanction.AdminAuthorityOrder
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		order, err := s.lockedAuthorityOrder(ctx, q, in.ID, in.ExpectedVersion)
		if err != nil {
			return err
		}
		if in.Position < 0 || in.Position >= len(order.Targets) {
			return invalidOn("TargetPosition", text.AuthorityOrderTargetPositionInvalid())
		}
		target := order.Targets[in.Position]
		if err := authorityBlocked(order.Availability().RecordNotice[in.Position]); err != nil {
			return err
		}
		now := s.now()
		v, err := validateNotice(order, target, in.Notice, []sanction.AuthorityNoticeKind{sanction.AuthorityNoticeNotified, sanction.AuthorityNoticeWithheld}, now, nil, "Notice")
		if err != nil {
			return err
		}
		if err := q.InsertAuthorityTargetNoticeHistory(ctx, store.InsertAuthorityTargetNoticeHistoryParams{
			OrderID: in.ID, Position: int16(in.Position), Now: now, AdminID: in.AdminID.UUID(), //nolint:gosec // 位置已檢查在 0 到 len(Targets)（最多 20）之內
		}); err != nil {
			return err
		}
		n, err := q.ReplaceWithheldAuthorityTargetNotice(ctx, store.ReplaceWithheldAuthorityTargetNoticeParams{
			OrderID: in.ID, Position: int16(in.Position), Notice: string(v.kind), //nolint:gosec // 同上
			NotifiedAt: v.notifiedAt, NoticeNote: v.note, RecheckOn: v.recheckOn,
			Now: ptrTime(now), AdminID: &in.AdminID,
		})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("seller：來函 %s 的對象 %d 不是暫不告知，卻沒有擋下", in.ID, in.Position)
		}
		if _, err := q.BumpAuthorityOrder(ctx, store.BumpAuthorityOrderParams{ID: in.ID, ExpectedVersion: order.Version}); errors.Is(err, pgx.ErrNoRows) {
			return errAuthorityOrderVersion()
		} else if err != nil {
			return err
		}
		if err := s.auditOrder(ctx, in.AdminID, in.Action, in.ID, map[string]any{"target_position": in.Position}); err != nil {
			return err
		}
		result, err = readAuthorityOrder(ctx, q, in.ID, now)
		return err
	})
	return result, err
}

func (s *Service) RevokeAuthorityOrder(ctx context.Context, in sanction.RevokeAuthorityOrderInput) (sanction.RevokeAuthorityOrderResult, error) {
	if err := sanction.NonNil(in.AdminID); err != nil {
		return sanction.RevokeAuthorityOrderResult{}, err
	}
	reason := trimtext.Trim(in.Reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > sanction.AuthorityNoteMaxRunes {
		return sanction.RevokeAuthorityOrderResult{}, invalidOn("Reason", text.AuthorityOrderRevokeReasonLength())
	}
	var result sanction.RevokeAuthorityOrderResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if err := s.lockOrderParties(ctx, q, in.ID); err != nil {
			return err
		}
		row, err := q.AuthorityOrderByID(ctx, in.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errAuthorityOrderNotFound()
		}
		if err != nil {
			return err
		}
		now := s.now()
		if row.RevokedByAdminID != nil && *row.RevokedByAdminID == in.AdminID {
			view, err := readAuthorityOrder(ctx, q, in.ID, now)
			result = sanction.RevokeAuthorityOrderResult{Order: view, AlreadyRevoked: true}
			return err
		}
		if err := authorityBlocked(toAuthorityOrder(row).Availability().Revoke); err != nil {
			return err
		}
		if row.Version != in.ExpectedVersion {
			return errAuthorityOrderVersion()
		}
		if err := s.d.Evidence.ReleaseOrderEvidence(ctx, in.ID); err != nil {
			return err
		}
		if _, err := q.RevokeAuthorityOrder(ctx, store.RevokeAuthorityOrderParams{
			ID: in.ID, ExpectedVersion: row.Version, Now: now, AdminID: in.AdminID.UUID(), Reason: reason,
		}); errors.Is(err, pgx.ErrNoRows) {
			return errAuthorityOrderVersion()
		} else if err != nil {
			return err
		}
		if err := s.retain.OrderRevoked(ctx, in.ID); err != nil {
			return err
		}
		if err := s.auditOrder(ctx, in.AdminID, in.Action, in.ID, nil); err != nil {
			return err
		}
		view, err := readAuthorityOrder(ctx, q, in.ID, now)
		result = sanction.RevokeAuthorityOrderResult{Order: view}
		return err
	})
	return result, err
}

func (s *Service) auditOrder(ctx context.Context, adminID ids.AdminID, action string, authorityOrderID ids.AuthorityOrderID, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: adminaudit.Actor{AdminID: adminID, Action: action}, TargetType: "authority_order", TargetID: authorityOrderID.String(), Detail: detail,
	})
}

func (s *Service) RecordAuthorityOrderMissingEvidence(ctx context.Context, authorityOrderID ids.AuthorityOrderID, productIDs []ids.ProductID) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("seller：RecordAuthorityOrderMissingEvidence 必須在 transaction 內呼叫")
	}
	return store.New(s.d.DB.Conn(ctx)).InsertAuthorityOrderMissingEvidence(ctx, store.InsertAuthorityOrderMissingEvidenceParams{OrderID: authorityOrderID.UUID(), ProductIds: ids.UUIDs(productIDs)})
}

func (s *Service) AuthorityOrder(ctx context.Context, id ids.AuthorityOrderID) (sanction.AdminAuthorityOrder, error) {
	var out sanction.AdminAuthorityOrder
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = readAuthorityOrder(ctx, store.New(s.d.DB.Conn(ctx)), id, s.now())
		return err
	})
	return out, err
}

func (s *Service) AuthorityOrders(ctx context.Context, in sanction.AuthorityOrderListInput) (sanction.AdminAuthorityOrderPage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.AdminAuthorityOrderPage{}, err
	}
	params := store.AdminAuthorityOrdersParams{PageSize: size + 1}
	if in.State != nil {
		if !slices.Contains(sanction.AuthorityOrderStateValues(), *in.State) {
			return sanction.AdminAuthorityOrderPage{}, invalidOn("State", text.ListStateInvalid())
		}
		state := string(*in.State)
		params.State = &state
	}
	if !in.AccountID.IsZero() {
		if err := sanction.NonNil(in.AccountID); err != nil {
			return sanction.AdminAuthorityOrderPage{}, err
		}
		params.AccountID = ids.UUIDPtr(&in.AccountID)
	}
	if in.After != nil {
		params.AfterAt, params.AfterID = &in.After.At, ids.UUIDPtr(&in.After.ID)
	}
	open := in.State != nil && *in.State == sanction.AuthorityStateOpen
	var page sanction.AdminAuthorityOrderPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.AdminAuthorityOrders(ctx, params)
		if err != nil {
			return err
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		if page.Items, err = readAuthorityOrders(ctx, q, rows, false, s.now()); err != nil {
			return err
		}
		if more {
			last := rows[size-1]
			cursor := sanction.AuthorityCursor{At: last.ReceivedAt, ID: last.ID}
			if open {
				cursor.At = last.DueAt
			}
			page.Next = &cursor
		}
		return nil
	})
	return page, err
}

func civilDay(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
