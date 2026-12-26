package governance

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func errInquiryNotFound(ctx context.Context) error {
	m, _ := uitext.For(uitext.LocaleFrom(ctx)).CommonError("NOT_FOUND")
	return apperr.ForUser(apperr.KindNotFound, m)
}

func toInquiry(row store.ModerationCaseInquiry) sanction.CaseInquiry {
	i := sanction.CaseInquiry{
		ID: row.ID, CaseID: row.CaseID, StoreID: row.StoreID, Kind: sanction.InquiryKind(row.Kind), Message: row.Message,
		CreatedAt: row.CreatedAt, CreatedByAdminID: row.CreatedByAdminID, DueAt: row.DueAt,
	}
	if row.ReplyReceivedAt != nil && row.ReplyBody != nil && row.ReplyChannel != nil && row.ReplyRecordedAt != nil {
		i.Reply = &sanction.InquiryReply{
			Body: *row.ReplyBody, Channel: sanction.InquiryReplyChannel(*row.ReplyChannel), ReceivedAt: *row.ReplyReceivedAt,
			RecordedAt: *row.ReplyRecordedAt,
		}
		if row.ReplyRecordedByAdminID != nil {
			i.Reply.RecordedByAdminID = *row.ReplyRecordedByAdminID
		}
		if row.RepliedByAccountID != nil {
			i.Reply.RepliedByAccountID = *row.RepliedByAccountID
		}
	}
	if row.WithdrawnAt != nil && row.WithdrawnByAdminID != nil && row.WithdrawCause != nil {
		i.Withdrawn = &sanction.InquiryWithdrawal{At: *row.WithdrawnAt, AdminID: *row.WithdrawnByAdminID, Cause: sanction.InquiryWithdrawCause(*row.WithdrawCause)}
	}
	return i
}

func adminInquiries(ctx context.Context, q *store.Queries, rows []store.ModerationCaseInquiry) ([]sanction.AdminInquiry, error) {
	out := make([]sanction.AdminInquiry, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(rows))
	index := make(map[uuid.UUID]int, len(rows))
	for i, r := range rows {
		inquiry := toInquiry(r)
		out[i] = sanction.AdminInquiry{CaseInquiry: inquiry, Availability: inquiry.Availability()}
		if inquiry.Reply != nil {
			ids = append(ids, r.ID)
			index[r.ID] = i
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	evidence, err := q.CaseInquiryEvidence(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, e := range evidence {
		reply := out[index[e.InquiryID]].Reply
		reply.Evidence = append(reply.Evidence, sanction.Evidence{AssetID: e.AssetID, ObjectKey: e.ObjectKey, Position: int(e.Position)})
	}
	return out, nil
}

func readInquiry(ctx context.Context, q *store.Queries, id uuid.UUID) (sanction.AdminInquiry, error) {
	row, err := q.CaseInquiryByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.AdminInquiry{}, errInquiryNotFound(ctx)
	}
	if err != nil {
		return sanction.AdminInquiry{}, err
	}
	views, err := adminInquiries(ctx, q, []store.ModerationCaseInquiry{row})
	if err != nil {
		return sanction.AdminInquiry{}, err
	}
	return views[0], nil
}

func inquiryBlocked(blocks []sanction.InquiryBlock) error {
	if len(blocks) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, blocks[0].Text())
}

func inquiryRequestHash(in sanction.CreateCaseInquiryInput, message string, due *time.Time) []byte {
	h := sha256.New()
	at := "-"
	if due != nil {
		at = due.UTC().Format(time.RFC3339Nano)
	}
	for _, p := range []string{in.CaseID.String(), string(in.Kind), message, at} {
		_, _ = fmt.Fprintf(h, "%d:%s|", len(p), p)
	}
	return h.Sum(nil)
}

func (s *Service) CreateInquiry(ctx context.Context, in sanction.CreateCaseInquiryInput) (sanction.CreateCaseInquiryResult, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.CreateCaseInquiryResult{}, err
	}
	if !slices.Contains(sanction.InquiryKindValues(), in.Kind) {
		return sanction.CreateCaseInquiryResult{}, invalidOn("Kind", text.InquiryKindRequired())
	}
	message := strings.TrimSpace(in.Message)
	if n := utf8.RuneCountInString(message); n == 0 || n > sanction.InquiryMessageMaxRunes {
		return sanction.CreateCaseInquiryResult{}, invalidOn("Message", text.InquiryMessageLength())
	}
	var due *time.Time
	if in.DueAt != nil {
		t := in.DueAt.UTC().Truncate(time.Microsecond)
		due = &t
	}
	var hash []byte
	if in.RequestID != nil {
		hash = inquiryRequestHash(in, message, due)
	}
	var result sanction.CreateCaseInquiryResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if replayed, ok, err := s.replayInquiry(ctx, q, in, hash); err != nil || ok {
			result = replayed
			return err
		}
		found, err := q.CaseByID(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errCaseNotFound()
		}
		if err != nil {
			return err
		}
		storeRow, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID)
		if err != nil {
			return err
		}
		locked, err := lockCase(ctx, q, in.CaseID, 0)
		if err != nil {
			return err
		}
		if replayed, ok, err := s.replayInquiry(ctx, q, in, hash); err != nil || ok {
			result = replayed
			return err
		}
		facts, err := caseFactsOf(ctx, q, locked.ID)
		if err != nil {
			return err
		}
		if err := caseBlocked(facts.Availability().CreateInquiry, sanction.CaseActionCreateInquiry); err != nil {
			return err
		}
		now := s.now()
		dueAt := now.Add(sanction.InquiryDefaultDue)
		if due != nil {
			dueAt = *due
			if d := dueAt.Sub(now); d < sanction.InquiryMinDue || d > sanction.InquiryMaxDue {
				return invalidOn("DueAt", text.InquiryDueRange())
			}
		}
		row, err := q.InsertCaseInquiry(ctx, store.InsertCaseInquiryParams{
			ID: uuid.NewV7(), CaseID: locked.ID, StoreID: locked.StoreID, Kind: string(in.Kind), Message: message, Now: now, AdminID: in.AdminID,
			DueAt: dueAt, RequestID: in.RequestID, RequestHash: hash,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			replayed, ok, rerr := s.replayInquiry(ctx, q, in, hash)
			if rerr != nil {
				return rerr
			}
			if !ok {
				return fmt.Errorf("seller：詢問的 request_id %s 衝突，卻查不到原本那一筆", in.RequestID)
			}
			result = replayed
			return nil
		}
		if err != nil {
			return err
		}
		if err := q.BumpCase(ctx, store.BumpCaseParams{ID: locked.ID, Now: now}); err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, sanction.CaseInquiryCreated{
			EventID: uuid.NewV7(), OccurredAt: now, InquiryID: row.ID, CaseID: locked.ID, StoreID: locked.StoreID,
			AccountID: storeRow.AccountID, Kind: in.Kind, DueAt: dueAt,
		}); err != nil {
			return err
		}
		inquiry, err := readInquiry(ctx, q, row.ID)
		if err != nil {
			return err
		}
		view, err := readCase(ctx, q, locked.ID, s.now())
		result = sanction.CreateCaseInquiryResult{Inquiry: inquiry, Case: view}
		return err
	})
	return result, err
}

func (s *Service) replayInquiry(ctx context.Context, q *store.Queries, in sanction.CreateCaseInquiryInput, hash []byte) (sanction.CreateCaseInquiryResult, bool, error) {
	if in.RequestID == nil {
		return sanction.CreateCaseInquiryResult{}, false, nil
	}
	row, err := q.CaseInquiryByRequest(ctx, store.CaseInquiryByRequestParams{AdminID: in.AdminID, RequestID: in.RequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return sanction.CreateCaseInquiryResult{}, false, nil
	}
	if err != nil {
		return sanction.CreateCaseInquiryResult{}, false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return sanction.CreateCaseInquiryResult{}, false, invalidOn("RequestID", text.InquiryRequestIdReused())
	}
	inquiry, err := readInquiry(ctx, q, row.ID)
	if err != nil {
		return sanction.CreateCaseInquiryResult{}, false, err
	}
	view, err := readCase(ctx, q, row.CaseID, s.now())
	return sanction.CreateCaseInquiryResult{Inquiry: inquiry, Case: view, Replayed: true}, true, err
}

func (s *Service) RecordInquiryReply(ctx context.Context, in sanction.RecordCaseInquiryReplyInput) (sanction.RecordCaseInquiryReplyResult, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.RecordCaseInquiryReplyResult{}, err
	}
	if !slices.Contains(sanction.AdminRecordableChannels(), in.Channel) {
		return sanction.RecordCaseInquiryReplyResult{}, invalidOn("Channel", text.InquiryChannelRequired())
	}
	if in.ReceivedAt.IsZero() {
		return sanction.RecordCaseInquiryReplyResult{}, invalidOn("ReceivedAt", text.InquiryReceiveTimeRange())
	}
	body := strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(body); n == 0 || n > sanction.InquiryReplyMaxRunes {
		return sanction.RecordCaseInquiryReplyResult{}, invalidOn("Body", text.InquiryBodyLength())
	}
	if err := sanction.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return sanction.RecordCaseInquiryReplyResult{}, err
	}
	received := in.ReceivedAt.UTC().Truncate(time.Microsecond)
	if _, err := store.New(s.d.DB.Conn(ctx)).CaseInquiryByID(ctx, in.InquiryID); errors.Is(err, pgx.ErrNoRows) {
		return sanction.RecordCaseInquiryReplyResult{}, errInquiryNotFound(ctx)
	} else if err != nil {
		return sanction.RecordCaseInquiryReplyResult{}, err
	}
	var result sanction.RecordCaseInquiryReplyResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := s.lockInquiry(ctx, q, in.InquiryID)
		if err != nil {
			return err
		}
		inquiry := toInquiry(locked)
		blocks := inquiry.Availability().RecordReply
		if len(blocks) > 0 && blocks[0] == sanction.InquiryBlockReplied {
			result, err = s.inquiryResult(ctx, q, inquiry)
			result.AlreadyRecorded = true
			return err
		}
		if err := inquiryBlocked(blocks); err != nil {
			return err
		}
		now := s.now()
		if received.Before(inquiry.CreatedAt.Truncate(time.Second)) || received.After(now) {
			return invalidOn("ReceivedAt", text.InquiryReceiveTimeRange())
		}
		if received.Before(inquiry.CreatedAt) {
			received = inquiry.CreatedAt
		}
		if _, err := q.RecordCaseInquiryReply(ctx, store.RecordCaseInquiryReplyParams{
			Body: body, Channel: string(in.Channel), ReceivedAt: received, Now: now, AdminID: in.AdminID, ID: inquiry.ID,
		}); err != nil {
			return err
		}
		evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{ID: in.AdminID, Admin: true}, in.EvidenceTokens)
		if err != nil {
			return err
		}
		for i, e := range evidence {
			if err := q.InsertCaseInquiryEvidence(ctx, store.InsertCaseInquiryEvidenceParams{
				InquiryID: inquiry.ID, Position: int32(i), AssetID: e.AssetID, ObjectKey: e.ObjectKey, //nolint:gosec // 位置最多 MaxEvidence
			}); err != nil {
				return err
			}
		}
		if err := q.BumpCase(ctx, store.BumpCaseParams{ID: inquiry.CaseID, Now: now}); err != nil {
			return err
		}
		result, err = s.inquiryResult(ctx, q, inquiry)
		return err
	})
	return result, err
}

func (s *Service) WithdrawInquiry(ctx context.Context, in sanction.WithdrawCaseInquiryInput) (sanction.WithdrawCaseInquiryResult, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.WithdrawCaseInquiryResult{}, err
	}
	var result sanction.WithdrawCaseInquiryResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := s.lockInquiry(ctx, q, in.InquiryID)
		if err != nil {
			return err
		}
		inquiry := toInquiry(locked)
		blocks := inquiry.Availability().Withdraw
		if len(blocks) > 0 && blocks[0] == sanction.InquiryBlockWithdrawn {
			view, err := s.inquiryResult(ctx, q, inquiry)
			result = sanction.WithdrawCaseInquiryResult{Inquiry: view.Inquiry, Case: view.Case, AlreadyWithdrawn: true}
			return err
		}
		if err := inquiryBlocked(blocks); err != nil {
			return err
		}
		now := s.now()
		if _, err := q.WithdrawCaseInquiry(ctx, store.WithdrawCaseInquiryParams{Now: now, AdminID: in.AdminID, ID: inquiry.ID}); err != nil {
			return err
		}
		if err := q.BumpCase(ctx, store.BumpCaseParams{ID: inquiry.CaseID, Now: now}); err != nil {
			return err
		}
		view, err := s.inquiryResult(ctx, q, inquiry)
		result = sanction.WithdrawCaseInquiryResult{Inquiry: view.Inquiry, Case: view.Case}
		return err
	})
	return result, err
}

func (s *Service) lockInquiry(ctx context.Context, q *store.Queries, id uuid.UUID) (store.ModerationCaseInquiry, error) {
	found, err := q.CaseInquiryByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, errInquiryNotFound(ctx)
	}
	if err != nil {
		return found, err
	}
	if _, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID); err != nil {
		return found, err
	}
	if _, err := lockCase(ctx, q, found.CaseID, 0); err != nil {
		return found, err
	}
	locked, err := q.LockCaseInquiry(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return locked, errInquiryNotFound(ctx)
	}
	return locked, err
}

func (s *Service) inquiryResult(ctx context.Context, q *store.Queries, inquiry sanction.CaseInquiry) (sanction.RecordCaseInquiryReplyResult, error) {
	view, err := readInquiry(ctx, q, inquiry.ID)
	if err != nil {
		return sanction.RecordCaseInquiryReplyResult{}, err
	}
	c, err := readCase(ctx, q, inquiry.CaseID, s.now())
	return sanction.RecordCaseInquiryReplyResult{Inquiry: view, Case: c}, err
}

func withdrawOpenInquiry(ctx context.Context, q *store.Queries, caseID uuid.UUID, adminID int64, now time.Time) error {
	_, err := q.WithdrawOpenCaseInquiry(ctx, store.WithdrawOpenCaseInquiryParams{Now: now, AdminID: adminID, CaseID: caseID})
	return err
}

func (s *Service) Inquiries(ctx context.Context, in sanction.CaseInquiryListInput) (sanction.AdminInquiryPage, error) {
	size, err := inquiryPageSize(in.PageSize)
	if err != nil {
		return sanction.AdminInquiryPage{}, err
	}
	params := store.CaseInquiriesParams{CaseID: in.CaseID, PageSize: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	var page sanction.AdminInquiryPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.CaseByID(ctx, in.CaseID); errors.Is(err, pgx.ErrNoRows) {
			return errCaseNotFound()
		} else if err != nil {
			return err
		}
		rows, err := q.CaseInquiries(ctx, params)
		if err != nil {
			return err
		}
		more := len(rows) > int(size)
		if more {
			rows = rows[:size]
		}
		if page.Items, err = adminInquiries(ctx, q, rows); err != nil {
			return err
		}
		if more {
			last := page.Items[size-1]
			page.Next = &sanction.InquiryCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		return nil
	})
	return page, err
}
