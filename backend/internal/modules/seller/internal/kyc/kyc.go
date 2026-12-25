package kyc

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/agreement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Identity interface {
	ContactEmail(ctx context.Context, accountID int64) (identity.ContactEmail, bool, error)
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.ReportingEnqueuer
	Media  model.Media

	Payment  Payment
	Identity Identity
	MAC      *seal.MAC

	Registry Registry
	Now      func() time.Time
	Logger   *slog.Logger
}

type Payment interface {
	Configured() bool
	RequestAccount(ctx context.Context, storeID int64, now time.Time) error
}

type Service struct {
	d Deps
	p protector
}

func New(d Deps) *Service {
	if d.Registry == nil || d.Payment == nil || d.Identity == nil {
		panic("kyc: Registry, Payment and Identity are required")
	}
	return &Service{d: d, p: protector{mac: d.MAC}}
}

func (s *Service) contactEmail(ctx context.Context, accountID int64) (string, bool, error) {
	c, ok, err := s.d.Identity.ContactEmail(ctx, accountID)
	if err != nil || !ok {
		return "", false, err
	}
	return c.Address, true, nil
}

func (s *Service) OwnerContactEmail(ctx context.Context, storeID int64) (string, bool, error) {
	owner, err := store.New(s.d.DB.Conn(ctx)).StoreByID(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return s.contactEmail(ctx, owner.AccountID)
}

func (s *Service) requireContactEmail(ctx context.Context, accountID int64) (string, error) {
	email, ok, err := s.contactEmail(ctx, accountID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", apperr.DeveloperOnly(apperr.KindFailedPrecondition, "contact email is required").WithReason(apperr.ReasonContactEmailRequired)
	}
	return email, nil
}

func errVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "application was modified")
}

func errAlreadyExists() error {
	return apperr.DeveloperOnly(apperr.KindAlreadyExists, "application already exists, update it with the version you read").WithReason(apperr.ReasonVersionConflict)
}

func (s *Service) actingStore(ctx context.Context, q *store.Queries, accountID int64, c model.Capability) (store.SellerStore, error) {
	row, err := q.CurrentStore(ctx, accountID)
	if err != nil {
		return row, model.Error(ctx, err)
	}
	current, err := stint.Load(ctx, q, row, s.d.Now().UTC())
	if err != nil {
		return row, err
	}
	return row, model.Authorize(uitext.LocaleFrom(ctx), current, c)
}

func (s *Service) SaveDraft(ctx context.Context, in model.KYCDraftInput) (model.KYCApplication, error) {
	if err := model.Positive(in.AccountID); err != nil {
		return model.KYCApplication{}, err
	}
	if in.ExpectedVersion < 0 {
		return model.KYCApplication{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is invalid").On("ExpectedVersion")
	}
	if err := validateDocumentInput(ctx, in); err != nil {
		return model.KYCApplication{}, err
	}
	now := s.d.Now().UTC()
	q := store.New(s.d.DB.Conn(ctx))
	storeRow, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite)
	if err != nil {
		return model.KYCApplication{}, err
	}
	base, create, err := s.draftBase(ctx, q, storeRow.StoreID, in.ExpectedVersion)
	if err != nil {
		return model.KYCApplication{}, err
	}
	next, diff, err := applyDraft(uitext.LocaleFrom(ctx), base, in, create, now)
	if err != nil {
		return model.KYCApplication{}, err
	}
	var out model.KYCApplication
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := stint.Lock(ctx, q, storeRow.StoreID)
		if err != nil {
			return err
		}
		if _, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite); err != nil {
			return err
		}
		current, err := s.lockCurrent(ctx, q, locked.StoreID)
		if err != nil {
			return err
		}
		if current != nil && !create && current.ApplicationID == next.ApplicationID && current.Version == in.ExpectedVersion {
			if err := requireEditable(ctx, *current); err != nil {
				return err
			}
		}
		var row store.SellerKycApplication
		switch {
		case create && current != nil:
			return errAlreadyExists()
		case !create && (current == nil || current.ApplicationID != next.ApplicationID || current.Version != in.ExpectedVersion):
			return errVersionConflict()
		case create:
			row, err = q.InsertKYCApplication(ctx, insertParams(next, now))
		default:
			row, err = q.UpdateKYCDraft(ctx, updateParams(next, in.ExpectedVersion, now))
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict()
			}
		}
		if err != nil {
			return err
		}
		if err := s.p.syncHashes(ctx, q, current, row, now); err != nil {
			return err
		}
		if current != nil && current.Status != row.Status {
			if err := stint.Invalidate(ctx, s.d.Jobs, locked); err != nil {
				return err
			}
		}
		docsBefore, err := q.KYCDocuments(ctx, row.ApplicationID)
		if err != nil {
			return err
		}
		uploaded, err := s.confirmUploads(ctx, in)
		if err != nil {
			return err
		}
		docsAfter, retired, err := s.mergeDocuments(ctx, q, row, in, uploaded)
		if err != nil {
			return err
		}
		if err := markDeleted(ctx, s.d.Media, retired); err != nil {
			return err
		}
		if current != nil {
			if err := resolveIssues(ctx, q, row.ApplicationID, now, diff, docsBefore, docsAfter); err != nil {
				return err
			}
		}
		out, err = s.sellerView(ctx, q, row, locked.AccountID)
		return err
	})
	if err != nil {
		return model.KYCApplication{}, err
	}
	return out, nil
}

func (s *Service) draftBase(ctx context.Context, q *store.Queries, storeID, expectedVersion int64) (row store.SellerKycApplication, create bool, err error) {
	current, err := q.CurrentKYCApplication(ctx, storeID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if expectedVersion != 0 {
			return row, false, errVersionConflict()
		}
		return store.SellerKycApplication{ApplicationID: uuid.NewV7(), StoreID: storeID}, true, nil
	case err != nil:
		return row, false, err
	case expectedVersion == 0:
		return row, false, errAlreadyExists()
	case current.Version != expectedVersion:
		return row, false, errVersionConflict()
	}
	if err := requireEditable(ctx, current); err != nil {
		return row, false, err
	}
	return current, false, nil
}

func requireEditable(ctx context.Context, row store.SellerKycApplication) error {
	status := model.KYCStatus(row.Status)
	if model.CanEditKYC(status) {
		return nil
	}
	return model.ErrKYCNotEditable(status, uitext.LocaleFrom(ctx))
}

func (s *Service) lockCurrent(ctx context.Context, q *store.Queries, storeID int64) (*store.SellerKycApplication, error) {
	current, err := q.CurrentKYCApplication(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	locked, err := q.LockKYCApplication(ctx, current.ApplicationID)
	if err != nil {
		return nil, err
	}
	return &locked, nil
}

func (s *Service) Mine(ctx context.Context, accountID int64) (model.KYCApplication, error) {
	if err := model.Positive(accountID); err != nil {
		return model.KYCApplication{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	storeRow, err := s.actingStore(ctx, q, accountID, model.CapAccountSelfRead)
	if err != nil {
		return model.KYCApplication{}, err
	}
	row, err := q.CurrentKYCApplication(ctx, storeRow.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.KYCApplication{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycApplicationNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.KYCApplication{}, err
	}
	return s.sellerView(ctx, q, row, storeRow.AccountID)
}

func (s *Service) sellerView(ctx context.Context, q *store.Queries, row store.SellerKycApplication, accountID int64) (model.KYCApplication, error) {
	return s.view(ctx, q, row, accountID)
}

func (s *Service) view(ctx context.Context, q *store.Queries, row store.SellerKycApplication, accountID int64) (model.KYCApplication, error) {
	out, _, err := s.viewWithReviews(ctx, q, row, accountID)
	return out, err
}

func (s *Service) viewWithReviews(ctx context.Context, q *store.Queries, row store.SellerKycApplication, accountID int64) (model.KYCApplication, []model.KYCReview, error) {
	out := toApplication(row, accountID)
	docs, err := q.KYCDocuments(ctx, row.ApplicationID)
	if err != nil {
		return out, nil, err
	}
	reviews, err := q.KYCReviews(ctx, row.ApplicationID)
	if err != nil {
		return out, nil, err
	}
	issueRows, err := q.KYCReviewIssues(ctx, row.ApplicationID)
	if err != nil {
		return out, nil, err
	}
	issues := issuesByReview(issueRows)
	out.Documents, out.LastRejection = toDocuments(docs), lastRejection(reviews, issues)
	out.OutstandingIssues = outstandingIssues(reviews, issueRows)
	out.MissingFields = missingFields(row)
	if out.MissingStoreFields, err = s.missingStoreFields(ctx, q, row.StoreID); err != nil {
		return out, nil, err
	}
	views := make([]model.KYCReview, len(reviews))
	for i, r := range reviews {
		views[i] = toReview(r, issues[r.ReviewID])
	}
	return out, views, nil
}

func (s *Service) Submit(ctx context.Context, in model.SubmitKYCInput) (model.KYCApplication, error) {
	if err := model.Positive(in.AccountID); err != nil {
		return model.KYCApplication{}, err
	}
	if err := model.CheckAgreements(uitext.LocaleFrom(ctx), model.SubmitKYCAgreements, in.AcceptedAgreements); err != nil {
		return model.KYCApplication{}, err
	}
	var out model.KYCApplication
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		storeRow, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite)
		if err != nil {
			return err
		}
		locked, err := stint.Lock(ctx, q, storeRow.StoreID)
		if err != nil {
			return err
		}
		if _, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite); err != nil {
			return err
		}
		row, err := s.lockOwn(ctx, q, locked.StoreID, in.ExpectedVersion, model.KYCStatusDraft, model.KYCStatusSubmitted, model.KYCStatusRejected, model.KYCStatusApproved)
		if err != nil {
			return err
		}
		if err := requireEditable(ctx, row); err != nil {
			return err
		}
		if err := complete(uitext.LocaleFrom(ctx), row); err != nil {
			return err
		}
		if _, err := s.requireContactEmail(ctx, locked.AccountID); err != nil {
			return err
		}
		missingStore, err := s.missingStoreFields(ctx, q, row.StoreID)
		if err != nil {
			return err
		}
		if len(missingStore) > 0 {
			return storeIncomplete(uitext.LocaleFrom(ctx), missingStore)
		}
		now := s.d.Now().UTC()
		if blocked, err := s.match(ctx, q, row, locked.AccountID, now); err != nil {
			return err
		} else if blocked {
			return model.ErrIdentityNotEligible(uitext.LocaleFrom(ctx))
		}
		updated, err := s.transition(ctx, q, row, model.KYCStatusSubmitted, now)
		if err != nil {
			return err
		}
		review, err := q.InsertKYCReview(ctx, reviewParams(row.ApplicationID, model.ReviewSubmit, nil, "", "", nil, now))
		if err != nil {
			return err
		}
		if err := agreement.Record(ctx, q, row.StoreID, locked.AccountID, in.AcceptedAgreements, now, agreement.Subject{SubmissionReviewID: &review.ReviewID},
			agreement.Source{ClientIP: in.ClientIP, UserAgent: in.UserAgent}); err != nil {
			return err
		}
		if row.SellerType == string(model.KYCCompany) {
			if _, err := s.requestRegistryCheck(ctx, q, row.ApplicationID, model.RegistrationRequestSubmit, nil, now); err != nil {
				return err
			}
		}
		err = events.Publish(ctx, s.d.Events, model.KYCSubmitted{
			EventID: review.ReviewID, OccurredAt: now, ApplicationID: row.ApplicationID, StoreID: row.StoreID, AccountID: locked.AccountID,
		})
		if err != nil {
			return err
		}
		out, err = s.sellerView(ctx, q, updated, locked.AccountID)
		return err
	})
	return out, err
}

func (s *Service) Cancel(ctx context.Context, in model.CancelKYCInput) (model.KYCApplication, error) {
	if err := model.Positive(in.AccountID); err != nil {
		return model.KYCApplication{}, err
	}
	reason, err := auditreason.Optional(in.Reason, "Reason")
	if err != nil {
		return model.KYCApplication{}, err
	}
	var out model.KYCApplication
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		storeRow, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite)
		if err != nil {
			return err
		}
		locked, err := stint.Lock(ctx, q, storeRow.StoreID)
		if err != nil {
			return err
		}
		if _, err := s.actingStore(ctx, q, in.AccountID, model.CapStorefrontWrite); err != nil {
			return err
		}
		row, err := s.lockOwn(ctx, q, locked.StoreID, in.ExpectedVersion, model.KYCStatusDraft, model.KYCStatusSubmitted)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		updated, err := s.transition(ctx, q, row, model.KYCStatusCancelled, now)
		if err != nil {
			return err
		}
		review, err := q.InsertKYCReview(ctx, reviewParams(row.ApplicationID, model.ReviewCancel, nil, reason, "", nil, now))
		if err != nil {
			return err
		}
		if err := retireApplicationDocuments(ctx, q, s.d.Media, row.ApplicationID); err != nil {
			return err
		}
		err = events.Publish(ctx, s.d.Events, model.KYCCancelled{
			EventID: review.ReviewID, OccurredAt: now, ApplicationID: row.ApplicationID, StoreID: row.StoreID, AccountID: locked.AccountID,
		})
		if err != nil {
			return err
		}
		out, err = s.sellerView(ctx, q, updated, locked.AccountID)
		return err
	})
	return out, err
}

func (s *Service) lockOwn(ctx context.Context, q *store.Queries, storeID, expectedVersion int64, from ...model.KYCStatus) (store.SellerKycApplication, error) {
	current, err := s.lockCurrent(ctx, q, storeID)
	if err != nil {
		return store.SellerKycApplication{}, err
	}
	if current == nil {
		return store.SellerKycApplication{}, apperr.ForUser(apperr.KindNotFound, sellertext.KycApplicationNotFound(uitext.LocaleFrom(ctx)))
	}
	if current.Version != expectedVersion {
		return store.SellerKycApplication{}, errVersionConflict()
	}
	for _, status := range from {
		if model.KYCStatus(current.Status) == status {
			return *current, nil
		}
	}
	return store.SellerKycApplication{}, apperr.ForUser(apperr.KindFailedPrecondition, sellertext.KycStateDisallowsAction(uitext.LocaleFrom(ctx)))
}

func (s *Service) transition(ctx context.Context, q *store.Queries, row store.SellerKycApplication, to model.KYCStatus, now time.Time) (store.SellerKycApplication, error) {
	params := store.TransitionKYCApplicationParams{
		ApplicationID: row.ApplicationID, ExpectedVersion: row.Version, FromStatus: row.Status, ToStatus: string(to), Now: now,
	}
	switch to {
	case model.KYCStatusSubmitted:
		params.SubmittedAt = &now
	case model.KYCStatusApproved, model.KYCStatusRejected:
		params.DecidedAt = &now
	case model.KYCStatusDraft, model.KYCStatusCancelled:
	}
	updated, err := q.TransitionKYCApplication(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return updated, errVersionConflict()
	}
	if err != nil {
		return updated, err
	}
	if to == model.KYCStatusApproved {
		if err := stint.StampFirstExposed(ctx, q, row.StoreID, now); err != nil {
			return updated, err
		}
	}
	return updated, stint.InvalidateByID(ctx, q, s.d.Jobs, row.StoreID)
}

type requirement struct {
	field   string
	message func(uitext.Locale) uitext.Message
	absent  func(row store.SellerKycApplication) bool
}

var requirements = []requirement{
	{"business.company_name", sellertext.KycCompanyNameRequired, func(r store.SellerKycApplication) bool { return r.CompanyName == nil }},
	{"business.tax_id", sellertext.KycTaxIdRequired, func(r store.SellerKycApplication) bool { return r.TaxID == nil }},
}

func missingFields(row store.SellerKycApplication) []string {
	out := []string{}
	for _, r := range requirements {
		if model.FieldAppliesTo(r.field, model.KYCSellerType(row.SellerType)) && r.absent(row) {
			out = append(out, r.field)
		}
	}
	return out
}

func complete(l uitext.Locale, row store.SellerKycApplication) error {
	missing := missingFields(row)
	if len(missing) == 0 {
		return nil
	}
	violations := make([]apperr.FieldViolation, 0, len(missing))
	for _, field := range missing {
		i := slices.IndexFunc(requirements, func(r requirement) bool { return r.field == field })
		violations = append(violations, apperr.UserViolation(field, requirements[i].message(l)))
	}
	return apperr.ForUser(apperr.KindInvalidInput, sellertext.KycApplicationIncomplete(l)).WithViolations(violations...)
}

var storeFieldLabels = map[string]func(uitext.Locale) uitext.Message{
	model.StoreFieldAddress:      sellertext.KycStoreFieldAddress,
	model.StoreFieldSupportEmail: sellertext.KycStoreFieldSupportEmail,
}

func storeIncomplete(l uitext.Locale, missing []string) error {
	labels := make([]string, 0, len(missing))
	for _, f := range missing {
		labels = append(labels, storeFieldLabels[f](l).String())
	}
	items := strings.Join(labels, sellertext.OnboardingProfileListSeparator(l).String())
	return apperr.ForUser(apperr.KindFailedPrecondition, sellertext.KycStoreIncomplete(l, sellertext.KycStoreIncompleteArgs{Items: items}))
}

func (s *Service) missingStoreFields(ctx context.Context, q *store.Queries, storeID int64) ([]string, error) {
	row, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return nil, model.Error(ctx, err)
	}
	return model.MissingStoreFields(stint.ToStore(row).Profile), nil
}

func reviewParams(applicationID uuid.UUID, action model.ReviewAction, admin *int64, text, internalNote string, registrationCheckID *uuid.UUID, now time.Time) store.InsertKYCReviewParams {
	p := store.InsertKYCReviewParams{
		ReviewID: uuid.NewV7(), ApplicationID: applicationID, Action: string(action), ReviewerAdminID: admin,
		RegistrationCheckID: registrationCheckID, Now: now,
	}
	if text != "" {
		p.Reason = &text
	}
	if internalNote != "" {
		p.InternalNote = &internalNote
	}
	return p
}
