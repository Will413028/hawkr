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
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/view"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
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
	inquiryIDs := make([]ids.CaseInquiryID, 0, len(rows))
	index := make(map[ids.CaseInquiryID]int, len(rows))
	for i, r := range rows {
		inquiry := toInquiry(r)
		out[i] = sanction.AdminInquiry{CaseInquiry: inquiry, Availability: inquiry.Availability()}
		if inquiry.Reply != nil {
			inquiryIDs = append(inquiryIDs, r.ID)
			index[r.ID] = i
		}
	}
	if len(inquiryIDs) == 0 {
		return out, nil
	}
	evidence, err := q.CaseInquiryEvidence(ctx, ids.UUIDs(inquiryIDs))
	if err != nil {
		return nil, err
	}
	for _, e := range evidence {
		reply := out[index[e.InquiryID]].Reply
		reply.Evidence = append(reply.Evidence, sanction.Evidence{AssetID: e.AssetID, ObjectKey: e.ObjectKey, Position: int(e.Position)})
	}
	return out, nil
}

func readInquiry(ctx context.Context, q *store.Queries, id ids.CaseInquiryID) (sanction.AdminInquiry, error) {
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

func requireActor(actor adminaudit.Actor) error {
	switch {
	case actor.AdminID.IsZero():
		return errors.New("moderation：Actor.AdminID 是空的，handler 沒有帶管理員")
	case actor.Action == "":
		return errors.New("moderation：Actor.Action 空白，handler 沒有帶 procedure 名稱")
	}
	return nil
}

func errModerationCaseNotFound() error {
	return apperr.ForUser(apperr.KindNotFound, text.CaseNotFound())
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

func (s *Service) CreateInquiry(ctx context.Context, in sanction.CreateCaseInquiryInput) (model.CreateInquiryResult, error) {
	actor := adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}
	if err := requireActor(actor); err != nil {
		return model.CreateInquiryResult{}, err
	}
	if !slices.Contains(sanction.InquiryKindValues(), in.Kind) {
		return model.CreateInquiryResult{}, invalidOn("Kind", text.InquiryKindRequired())
	}
	message := strings.TrimSpace(in.Message)
	if n := utf8.RuneCountInString(message); n == 0 || n > sanction.InquiryMessageMaxRunes {
		return model.CreateInquiryResult{}, invalidOn("Message", text.InquiryMessageLength())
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
	var result model.CreateInquiryResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if replayed, ok, err := s.replayInquiry(ctx, q, in, hash); err != nil || ok {
			result = replayed
			return err
		}
		found, err := q.GetCase(ctx, in.CaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errModerationCaseNotFound()
		}
		if err != nil {
			return err
		}
		if found.SubjectStoreID == nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CaseUnavailableNotStore()).On("CaseID")
		}
		standing, err := s.d.Stores.LockStoreAccount(ctx, *found.SubjectStoreID)
		if err != nil {
			return err
		}
		locked, err := q.LockCaseByID(ctx, in.CaseID)
		if err != nil {
			return err
		}
		if replayed, ok, err := s.replayInquiry(ctx, q, in, hash); err != nil || ok {
			result = replayed
			return err
		}
		open, err := q.OpenCaseInquiries(ctx, []uuid.UUID{locked.ID.UUID()})
		if err != nil {
			return err
		}
		if locked.ClosedAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CaseUnavailableClosed())
		}
		if standing.PurgedAt != nil {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CaseUnavailableStorePurged())
		}
		if len(open) > 0 {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CaseUnavailableInquiryOpen())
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
			ID: ids.New[ids.CaseInquiryID](uuid.NewV7), CaseID: locked.ID, StoreID: standing.StoreID, Kind: string(in.Kind), Message: message, Now: now, AdminID: in.AdminID,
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
		food, err := q.CaseHasSubmissionOfCategory(ctx, store.CaseHasSubmissionOfCategoryParams{CaseID: locked.ID, Category: string(policy.FoodSafety)})
		if err != nil {
			return err
		}
		if _, err := q.SetCaseClock(ctx, view.ClockParams(locked.ID, view.Clock(locked).Inquired(now, food))); err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, sanction.CaseInquiryCreated{
			EventID: uuid.NewV7(), OccurredAt: now, InquiryID: row.ID, CaseID: locked.ID, StoreID: standing.StoreID,
			AccountID: standing.AccountID, Kind: in.Kind, DueAt: dueAt,
		}); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, locked.ID, row.ID); err != nil {
			return err
		}
		inquiry, err := readInquiry(ctx, q, row.ID)
		if err != nil {
			return err
		}
		c, err := view.Summary(ctx, q, locked.ID)
		result = model.CreateInquiryResult{Inquiry: inquiry, Case: c}
		return err
	})
	return result, err
}

func (s *Service) replayInquiry(ctx context.Context, q *store.Queries, in sanction.CreateCaseInquiryInput, hash []byte) (model.CreateInquiryResult, bool, error) {
	if in.RequestID == nil {
		return model.CreateInquiryResult{}, false, nil
	}
	row, err := q.CaseInquiryByRequest(ctx, store.CaseInquiryByRequestParams{AdminID: in.AdminID, RequestID: in.RequestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CreateInquiryResult{}, false, nil
	}
	if err != nil {
		return model.CreateInquiryResult{}, false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return model.CreateInquiryResult{}, false, invalidOn("RequestID", text.InquiryRequestIdReused())
	}
	inquiry, err := readInquiry(ctx, q, row.ID)
	if err != nil {
		return model.CreateInquiryResult{}, false, err
	}
	c, err := view.Summary(ctx, q, row.CaseID)
	return model.CreateInquiryResult{Inquiry: inquiry, Case: c, Replayed: true}, true, err
}

func (s *Service) RecordInquiryReply(ctx context.Context, in sanction.RecordCaseInquiryReplyInput) (model.RecordInquiryReplyResult, error) {
	actor := adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}
	if err := requireActor(actor); err != nil {
		return model.RecordInquiryReplyResult{}, err
	}
	if !slices.Contains(sanction.AdminRecordableChannels(), in.Channel) {
		return model.RecordInquiryReplyResult{}, invalidOn("Channel", text.InquiryChannelRequired())
	}
	if in.ReceivedAt.IsZero() {
		return model.RecordInquiryReplyResult{}, invalidOn("ReceivedAt", text.InquiryReceiveTimeRange())
	}
	body := strings.TrimSpace(in.Body)
	if n := utf8.RuneCountInString(body); n == 0 || n > sanction.InquiryReplyMaxRunes {
		return model.RecordInquiryReplyResult{}, invalidOn("Body", text.InquiryBodyLength())
	}
	if err := sanction.CheckEvidenceTokens(uitext.LocaleFrom(ctx), in.EvidenceTokens); err != nil {
		return model.RecordInquiryReplyResult{}, err
	}
	received := in.ReceivedAt.UTC().Truncate(time.Microsecond)
	if _, err := store.New(s.d.DB.Conn(ctx)).CaseInquiryByID(ctx, in.InquiryID); errors.Is(err, pgx.ErrNoRows) {
		return model.RecordInquiryReplyResult{}, errInquiryNotFound(ctx)
	} else if err != nil {
		return model.RecordInquiryReplyResult{}, err
	}
	var result model.RecordInquiryReplyResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, c, err := s.lockInquiry(ctx, q, in.InquiryID)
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
			Body: body, Channel: string(in.Channel), ReceivedAt: received, Now: now, AdminID: in.AdminID.UUID(), ID: inquiry.ID,
		}); err != nil {
			return err
		}
		evidence, err := sanction.ConfirmEvidence(ctx, s.d.Media, media.Uploader{AdminID: in.AdminID}, in.EvidenceTokens)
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
		if err := s.resume(ctx, q, c, now); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, inquiry.CaseID, inquiry.ID); err != nil {
			return err
		}
		result, err = s.inquiryResult(ctx, q, inquiry)
		return err
	})
	return result, err
}

func (s *Service) WithdrawInquiry(ctx context.Context, in sanction.WithdrawCaseInquiryInput) (model.WithdrawInquiryResult, error) {
	actor := adminaudit.Actor{AdminID: in.AdminID, Action: in.Action}
	if err := requireActor(actor); err != nil {
		return model.WithdrawInquiryResult{}, err
	}
	var result model.WithdrawInquiryResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, c, err := s.lockInquiry(ctx, q, in.InquiryID)
		if err != nil {
			return err
		}
		inquiry := toInquiry(locked)
		blocks := inquiry.Availability().Withdraw
		if len(blocks) > 0 && blocks[0] == sanction.InquiryBlockWithdrawn {
			view, err := s.inquiryResult(ctx, q, inquiry)
			result = model.WithdrawInquiryResult{Inquiry: view.Inquiry, Case: view.Case, AlreadyWithdrawn: true}
			return err
		}
		if err := inquiryBlocked(blocks); err != nil {
			return err
		}
		now := s.now()
		if _, err := q.WithdrawCaseInquiry(ctx, store.WithdrawCaseInquiryParams{Now: now, AdminID: in.AdminID.UUID(), ID: inquiry.ID}); err != nil {
			return err
		}
		if err := s.resume(ctx, q, c, now); err != nil {
			return err
		}
		if err := s.audit(ctx, actor, inquiry.CaseID, inquiry.ID); err != nil {
			return err
		}
		view, err := s.inquiryResult(ctx, q, inquiry)
		result = model.WithdrawInquiryResult{Inquiry: view.Inquiry, Case: view.Case}
		return err
	})
	return result, err
}

func (s *Service) lockInquiry(ctx context.Context, q *store.Queries, id ids.CaseInquiryID) (store.ModerationCaseInquiry, store.ModerationCase, error) {
	var c store.ModerationCase
	found, err := q.CaseInquiryByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, c, errInquiryNotFound(ctx)
	}
	if err != nil {
		return found, c, err
	}
	if _, err := s.d.Stores.LockStoreAccount(ctx, found.StoreID); err != nil {
		return found, c, err
	}
	if c, err = q.LockCaseByID(ctx, found.CaseID); err != nil {
		return found, c, err
	}
	locked, err := q.LockCaseInquiry(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return locked, c, errInquiryNotFound(ctx)
	}
	return locked, c, err
}

func (s *Service) resume(ctx context.Context, q *store.Queries, c store.ModerationCase, now time.Time) error {
	_, err := q.SetCaseClock(ctx, view.ClockParams(c.ID, view.Clock(c).Resumed(now)))
	return err
}

func (s *Service) audit(ctx context.Context, actor adminaudit.Actor, caseID ids.CaseID, inquiryID ids.CaseInquiryID) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{
		Actor: actor, TargetType: "moderation_case", TargetID: caseID.String(), Detail: map[string]any{"inquiry_id": inquiryID.String()},
	})
}

func (s *Service) inquiryResult(ctx context.Context, q *store.Queries, inquiry sanction.CaseInquiry) (model.RecordInquiryReplyResult, error) {
	read, err := readInquiry(ctx, q, inquiry.ID)
	if err != nil {
		return model.RecordInquiryReplyResult{}, err
	}
	c, err := view.Summary(ctx, q, inquiry.CaseID)
	return model.RecordInquiryReplyResult{Inquiry: read, Case: c}, err
}

func (s *Service) Inquiries(ctx context.Context, in sanction.CaseInquiryListInput) (sanction.AdminInquiryPage, error) {
	size, err := inquiryPageSize(in.PageSize)
	if err != nil {
		return sanction.AdminInquiryPage{}, err
	}
	params := store.CaseInquiriesParams{CaseID: in.CaseID, PageSize: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, ids.UUIDPtr(&in.After.ID)
	}
	var page sanction.AdminInquiryPage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.GetCase(ctx, in.CaseID); errors.Is(err, pgx.ErrNoRows) {
			return errModerationCaseNotFound()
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
