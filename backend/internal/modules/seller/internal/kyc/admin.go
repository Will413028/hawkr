package kyc

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) AdminList(ctx context.Context, in model.KYCListInput) (model.KYCPage, error) {
	size, err := pagination.PageSize(in.PageSize, 20, 100)
	if err != nil {
		return model.KYCPage{}, err
	}
	pattern := model.LikePattern(in.Query)
	var status *string
	if in.Status != nil {
		if !slices.Contains(model.KYCStatusValues(), *in.Status) || *in.Status == model.KYCStatusDraft {
			return model.KYCPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "status is invalid").On("Status")
		}
		v := string(*in.Status)
		status = &v
	}
	var afterAt *time.Time
	var afterID *uuid.UUID
	if in.After != nil {
		afterAt, afterID = &in.After.SubmittedAt, &in.After.ApplicationID
	}
	q := store.New(s.d.DB.Conn(ctx))
	var items []model.KYCApplication
	if in.OldestFirst() {
		rows, err := q.AdminKYCApplicationsOldestFirst(ctx, store.AdminKYCApplicationsOldestFirstParams{
			Status: status, QueryPattern: pattern, AfterSubmittedAt: afterAt, AfterID: afterID, PageSize: size + 1,
		})
		if err != nil {
			return model.KYCPage{}, err
		}
		for _, r := range rows {
			item := toApplication(r.SellerKycApplication, r.AccountID)
			item.StoreName = r.StoreName
			items = append(items, item)
		}
	} else {
		rows, err := q.AdminKYCApplications(ctx, store.AdminKYCApplicationsParams{
			Status: status, QueryPattern: pattern, AfterSubmittedAt: afterAt, AfterID: afterID, PageSize: size + 1,
		})
		if err != nil {
			return model.KYCPage{}, err
		}
		for _, r := range rows {
			item := toApplication(r.SellerKycApplication, r.AccountID)
			item.StoreName = r.StoreName
			items = append(items, item)
		}
	}
	hasMore := len(items) > int(size)
	if hasMore {
		items = items[:size]
	}
	page := model.KYCPage{Items: items}
	if page.Items == nil {
		page.Items = []model.KYCApplication{}
	}
	if hasMore {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.KYCCursor{SubmittedAt: *last.SubmittedAt, ApplicationID: last.ID}
	}
	return page, nil
}

func (s *Service) AdminGet(ctx context.Context, applicationID uuid.UUID) (model.KYCAdminApplication, error) {
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.KYCApplicationByID(ctx, applicationID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Status == string(model.KYCStatusDraft)) {
		return model.KYCAdminApplication{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewNotFound())
	}
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	return s.adminView(ctx, q, row)
}

func (s *Service) adminView(ctx context.Context, q *store.Queries, row store.SellerKycApplication) (model.KYCAdminApplication, error) {
	shown, err := s.latestCheck(ctx, q, row)
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	return s.adminViewWith(ctx, q, row, shown)
}

func (s *Service) adminViewWith(ctx context.Context, q *store.Queries, row store.SellerKycApplication, shown shownCheck) (model.KYCAdminApplication, error) {
	owner, err := q.StoreByID(ctx, row.StoreID)
	if err != nil {
		return model.KYCAdminApplication{}, model.Error(ctx, err)
	}
	view, reviews, err := s.viewWithReviews(ctx, q, row, owner.AccountID)
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	st, state, err := s.reviewFacts(ctx, q, owner, row)
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	out := model.KYCAdminApplication{
		KYCApplication:     view,
		IssuableFields:     model.IssuableFields(model.KYCSellerType(row.SellerType)),
		ApproveUnavailable: model.KYCActionUnavailableReasons(st, state, model.StoreActionApproveKYC),
		RejectUnavailable:  model.KYCActionUnavailableReasons(st, state, model.StoreActionRejectKYC),
		RequeryUnavailable: model.KYCActionUnavailableReasons(st, state, model.StoreActionRequeryKYC),
	}
	if row.Status == string(model.KYCStatusCancelled) {
		out.Documents = nil
	}
	refs, err := q.KYCReviewRegistrationChecks(ctx, row.ApplicationID)
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	for _, review := range reviews {
		if i := slices.IndexFunc(refs, func(ref store.KYCReviewRegistrationChecksRow) bool { return ref.ReviewID == review.ID }); i >= 0 {
			review.RegistrationCheckSeq, review.RegistrationCheckQueriedAt = refs[i].Seq, refs[i].QueriedAt
		}
		out.Reviews = append(out.Reviews, review)
	}
	if shown.row != nil {
		check := toRegistrationCheck(*shown.row)
		out.RegistrationCheck = &check
	}
	if row.SellerType == string(model.KYCCompany) {
		pending, err := q.PendingKYCRegistrationCheck(ctx, row.ApplicationID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return model.KYCAdminApplication{}, err
		default:
			if pending.Seq > shown.seq() {
				check := toPendingCheck(pending)
				out.PendingRegistrationCheck = &check
			}
		}
	}
	return out, nil
}

func requireVisible(ctx context.Context, q *store.Queries, applicationID uuid.UUID) error {
	row, err := q.KYCApplicationByID(ctx, applicationID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Status == string(model.KYCStatusDraft)) {
		return apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewNotFound())
	}
	return err
}

func (s *Service) ListDocumentAccesses(ctx context.Context, in model.KYCAuditListInput) (model.KYCDocumentAccessPage, error) {
	size, err := pagination.PageSize(in.PageSize, 20, 100)
	if err != nil {
		return model.KYCDocumentAccessPage{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	if err := requireVisible(ctx, q, in.ApplicationID); err != nil {
		return model.KYCDocumentAccessPage{}, err
	}
	params := store.ListKYCDocumentAccessesParams{ApplicationID: in.ApplicationID, PageSize: size + 1}
	if in.After != nil {
		params.AfterAt, params.AfterID = &in.After.At, &in.After.ID
	}
	rows, err := q.ListKYCDocumentAccesses(ctx, params)
	if err != nil {
		return model.KYCDocumentAccessPage{}, err
	}
	hasMore := len(rows) > int(size)
	if hasMore {
		rows = rows[:size]
	}
	page := model.KYCDocumentAccessPage{Items: make([]model.KYCDocumentAccess, 0, len(rows))}
	for _, a := range rows {
		page.Items = append(page.Items, model.KYCDocumentAccess{
			ID: a.AccessID, AdminID: a.AdminID, Position: int(a.Position), AssetID: a.AssetID.String(), AccessedAt: a.AccessedAt,
		})
	}
	if hasMore {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.KYCAuditCursor{At: last.AccessedAt, ID: last.ID}
	}
	return page, nil
}

func (s *Service) ForStore(ctx context.Context, storeID int64) (view model.KYCApplication, ok bool, err error) {
	if err := model.Positive(storeID); err != nil {
		return model.KYCApplication{}, false, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	owner, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return model.KYCApplication{}, false, model.Error(ctx, err)
	}
	row, err := q.CurrentKYCApplication(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.Status == string(model.KYCStatusDraft)) {
		return model.KYCApplication{}, false, nil
	}
	if err != nil {
		return model.KYCApplication{}, false, err
	}
	view, err = s.view(ctx, q, row, owner.AccountID)
	if err != nil {
		return view, false, err
	}
	one := []model.KYCApplication{view}
	if err := s.loadDeadlines(ctx, q, one); err != nil {
		return model.KYCApplication{}, false, err
	}
	return one[0], true, nil
}

func (s *Service) loadDeadlines(ctx context.Context, q *store.Queries, apps []model.KYCApplication) error {
	if len(apps) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
	}
	rows, err := q.ReviewKYCApplicationByIDs(ctx, store.ReviewKYCApplicationByIDsParams{At: s.d.Now().UTC().Truncate(time.Microsecond), Ids: ids})
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID]*model.Deadline, len(rows))
	for _, r := range rows {
		byID[r.KycApplicationID] = &model.Deadline{Start: r.StartAt, Due: r.DueAt}
	}
	for i := range apps {
		apps[i].DecideDeadline = byID[apps[i].ID]
	}
	return nil
}

func (s *Service) lockApplication(ctx context.Context, q *store.Queries, applicationID uuid.UUID) (store.SellerStore, store.SellerKycApplication, error) {
	probe, err := q.KYCApplicationByID(ctx, applicationID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && probe.Status == string(model.KYCStatusDraft)) {
		return store.SellerStore{}, probe, apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewNotFound())
	}
	if err != nil {
		return store.SellerStore{}, probe, err
	}
	locked, err := stint.LockAccountOf(ctx, q, probe.StoreID)
	if err != nil {
		return locked, probe, err
	}
	row, err := q.LockKYCApplication(ctx, applicationID)
	return locked, row, err
}

func (s *Service) lockForReview(ctx context.Context, q *store.Queries, applicationID uuid.UUID, expectedVersion, expectedCheckSeq int64, action model.StoreAction) (store.SellerStore, store.SellerKycApplication, shownCheck, error) {
	locked, row, err := s.lockApplication(ctx, q, applicationID)
	if err != nil {
		return locked, row, shownCheck{}, err
	}
	if row.Version != expectedVersion {
		return locked, row, shownCheck{}, errVersionConflict()
	}
	shown, err := s.latestCheck(ctx, q, row)
	if err != nil {
		return locked, row, shown, err
	}
	if shown.seq() != expectedCheckSeq {
		return locked, row, shown, errVersionConflict()
	}
	reasons, err := s.reviewReasons(ctx, q, locked, row, action)
	if err != nil {
		return locked, row, shown, err
	}
	if len(reasons) > 0 {
		return locked, row, shown, model.ErrStoreActionUnavailable(reasons, action)
	}
	return locked, row, shown, nil
}

func (s *Service) reviewFacts(ctx context.Context, q *store.Queries, owner store.SellerStore, row store.SellerKycApplication) (model.Store, model.KYCApplicationState, error) {
	st, err := stint.Load(ctx, q, owner, s.d.Now().UTC())
	if err != nil {
		return model.Store{}, model.KYCApplicationState{}, err
	}
	return st, model.KYCApplicationState{Status: model.KYCStatus(row.Status), SellerType: model.KYCSellerType(row.SellerType)}, nil
}

func (s *Service) reviewReasons(ctx context.Context, q *store.Queries, locked store.SellerStore, row store.SellerKycApplication, action model.StoreAction) ([]model.StoreActionUnavailableReason, error) {
	st, state, err := s.reviewFacts(ctx, q, locked, row)
	if err != nil {
		return nil, err
	}
	return model.KYCActionUnavailableReasons(st, state, action), nil
}

func (s *Service) Approve(ctx context.Context, in model.ApproveKYCInput) (model.KYCAdminApplication, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.KYCAdminApplication{}, err
	}
	comment, err := auditreason.Optional(in.Comment, "Comment")
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	var out model.KYCAdminApplication
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, row, shown, err := s.lockForReview(ctx, q, in.ApplicationID, in.ExpectedVersion, in.ExpectedCheckSeq, model.StoreActionApproveKYC)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		blocked, err := s.match(ctx, q, row, locked.AccountID, now)
		if err != nil {
			return err
		}
		if blocked {
			return model.ErrIdentityNotEligible(uitext.LocaleFrom(ctx))
		}
		updated, err := s.transition(ctx, q, row, model.KYCStatusApproved, now)
		if err != nil {
			return err
		}
		review, err := q.InsertKYCReview(ctx, reviewParams(row.ApplicationID, model.ReviewApprove, &in.AdminID, comment, "", shown.id(), now))
		if err != nil {
			return err
		}
		if err := s.d.Payment.RequestAccount(ctx, row.StoreID, locked.AccountID, now); err != nil {
			return err
		}
		err = events.Publish(ctx, s.d.Events, model.KYCApproved{
			EventID: review.ReviewID, OccurredAt: now, ApplicationID: row.ApplicationID, StoreID: row.StoreID, AccountID: locked.AccountID,
		})
		if err != nil {
			return err
		}
		out, err = s.adminViewWith(ctx, q, updated, shown)
		return err
	})
	return out, err
}

func (s *Service) Reject(ctx context.Context, in model.RejectKYCInput) (model.KYCAdminApplication, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.KYCAdminApplication{}, err
	}
	reason, err := auditreason.Required(in.Reason, "Reason")
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	note, err := auditreason.Optional(in.InternalNote, "InternalNote")
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	issues, err := validateIssues(in.Issues)
	if err != nil {
		return model.KYCAdminApplication{}, err
	}
	var out model.KYCAdminApplication
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, row, shown, err := s.lockForReview(ctx, q, in.ApplicationID, in.ExpectedVersion, in.ExpectedCheckSeq, model.StoreActionRejectKYC)
		if err != nil {
			return err
		}
		docs, err := q.KYCDocuments(ctx, row.ApplicationID)
		if err != nil {
			return err
		}
		if err := checkIssuesAgainstApplication(issues, model.KYCSellerType(row.SellerType), docs); err != nil {
			return err
		}
		now := s.d.Now().UTC()
		updated, err := s.transition(ctx, q, row, model.KYCStatusRejected, now)
		if err != nil {
			return err
		}
		review, err := q.InsertKYCReview(ctx, reviewParams(row.ApplicationID, model.ReviewReject, &in.AdminID, reason, note, shown.id(), now))
		if err != nil {
			return err
		}
		if err := insertIssues(ctx, q, review.ReviewID, issues); err != nil {
			return err
		}
		err = events.Publish(ctx, s.d.Events, model.KYCRejected{
			EventID: review.ReviewID, OccurredAt: now, ApplicationID: row.ApplicationID, StoreID: row.StoreID,
			AccountID: locked.AccountID, Reason: reason,
		})
		if err != nil {
			return err
		}
		out, err = s.adminViewWith(ctx, q, updated, shown)
		return err
	})
	return out, err
}

func (s *Service) ReadDocument(ctx context.Context, in model.ReadKYCDocumentInput) (model.FileContent, error) {
	if err := model.Positive(in.AdminID); err != nil {
		return model.FileContent{}, err
	}
	if in.Position < 0 || in.Position >= model.MaxCompanyDocuments {
		return model.FileContent{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewDocumentNotFound())
	}
	var doc store.SellerKycDocument
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		row, err := q.KYCApplicationByID(ctx, in.ApplicationID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.PiiPurgedAt != nil || row.Status == string(model.KYCStatusDraft) || row.Status == string(model.KYCStatusCancelled))) {
			return apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewDocumentNotFound())
		}
		if err != nil {
			return err
		}
		docs, err := q.KYCDocuments(ctx, in.ApplicationID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(docs, func(d store.SellerKycDocument) bool { return int(d.Position) == in.Position })
		if i < 0 {
			return apperr.ForUser(apperr.KindNotFound, sellertext.KycReviewDocumentNotFound())
		}
		doc = docs[i]
		_, err = q.InsertKYCDocumentAccess(ctx, store.InsertKYCDocumentAccessParams{
			AccessID: uuid.NewV7(), ApplicationID: in.ApplicationID, Position: int32(in.Position), //nolint:gosec // position < 10
			AssetID: doc.AssetID, AdminID: in.AdminID, Now: now,
		})
		return err
	})
	if err != nil {
		return model.FileContent{}, err
	}
	return model.ReadSecure(ctx, s.d.Media, doc.AssetID)
}

func (s *Service) ReadOwnDocument(ctx context.Context, in model.ReadOwnKYCDocumentInput) (model.FileContent, error) {
	if err := model.Positive(in.AccountID); err != nil {
		return model.FileContent{}, err
	}
	if in.Position < 0 || in.Position >= model.MaxCompanyDocuments {
		return model.FileContent{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycOwnDocumentNotFound(uitext.LocaleFrom(ctx)))
	}
	q := store.New(s.d.DB.Conn(ctx))
	storeRow, err := s.actingStore(ctx, q, in.AccountID, model.CapAccountSelfRead)
	if err != nil {
		return model.FileContent{}, err
	}
	row, err := q.CurrentKYCApplication(ctx, storeRow.StoreID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.PiiPurgedAt != nil) {
		return model.FileContent{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycOwnDocumentNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.FileContent{}, err
	}
	docs, err := q.KYCDocuments(ctx, row.ApplicationID)
	if err != nil {
		return model.FileContent{}, err
	}
	i := slices.IndexFunc(docs, func(d store.SellerKycDocument) bool { return int(d.Position) == in.Position })
	if i < 0 {
		return model.FileContent{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycOwnDocumentNotFound(uitext.LocaleFrom(ctx)))
	}
	return model.ReadSecure(ctx, s.d.Media, docs[i].AssetID)
}

func (s *Service) MatchCertHolder(ctx context.Context, storeID int64, holderName string) (model.CertHolderMatch, error) {
	if err := model.Positive(storeID); err != nil {
		return model.CertHolderMatch{}, err
	}
	none := model.CertHolderMatch{Field: model.CertHolderNone}
	q := store.New(s.d.DB.Conn(ctx))
	owner, err := q.StoreByID(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner.Status == string(model.Closed)) {
		return none, nil
	}
	if err != nil {
		return model.CertHolderMatch{}, err
	}
	row, err := q.CurrentKYCApplication(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, nil
	}
	if err != nil {
		return model.CertHolderMatch{}, err
	}
	if row.Status != string(model.KYCStatusApproved) {
		return none, nil
	}
	return model.MatchCertHolder(holderName, row.CompanyName), nil
}
