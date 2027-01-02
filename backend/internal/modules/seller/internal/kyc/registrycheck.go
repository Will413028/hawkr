package kyc

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Registry interface {
	Lookup(ctx context.Context, taxID string) (reg gcis.Registration, found bool, err error)
}

const (
	registryCallTimeout   = 15 * time.Second
	registryJobTimeout    = 60 * time.Second
	registryWriteTimeout  = 15 * time.Second
	registryMaxAttempts   = 8
	registryDeadline      = 15 * time.Minute
	registrySweepInterval = time.Minute
	registryResyncIdle    = 3 * time.Minute
	registrySweepBatch    = 100
)

func registryCheckDeadline(requestedAt time.Time) time.Time { return requestedAt.Add(registryDeadline) }

type RegistryCheckArgs struct {
	CheckID uuid.UUID `json:"check_id" river:"unique"`
}

func (RegistryCheckArgs) Kind() string { return "seller.kyc_registry_check" }

func (RegistryCheckArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(registryMaxAttempts)
}

func (s *Service) enqueueRegistryCheck(ctx context.Context, checkID uuid.UUID) (inserted bool, err error) {
	args := RegistryCheckArgs{CheckID: checkID}
	opts := args.InsertOpts()
	return s.d.Jobs.EnqueueReport(ctx, args, &opts)
}

func (s *Service) requestRegistryCheck(ctx context.Context, q *store.Queries, applicationID uuid.UUID, kind model.RegistrationRequestKind, adminID *ids.AdminID, now time.Time) (store.SellerKycRegistrationCheck, error) {
	row, err := q.InsertKYCRegistrationCheck(ctx, store.InsertKYCRegistrationCheckParams{
		CheckID: uuid.NewV7(), ApplicationID: applicationID, RequestKind: string(kind), RequestedByAdminID: adminID, Now: now,
		DeadlineAt: registryCheckDeadline(now),
	})
	if err != nil {
		return store.SellerKycRegistrationCheck{}, err
	}
	_, err = s.enqueueRegistryCheck(ctx, row.CheckID)
	return row, err
}

func (s *Service) RequeryRegistration(ctx context.Context, in model.RequeryKYCRegistrationInput) (model.RegistrationCheck, error) {
	if err := model.NonNil(in.AdminID); err != nil {
		return model.RegistrationCheck{}, err
	}
	var out model.RegistrationCheck
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, row, err := s.lockApplication(ctx, q, in.ApplicationID)
		if err != nil {
			return err
		}
		reasons, err := s.reviewReasons(ctx, q, locked, row, model.StoreActionRequeryKYC)
		if err != nil {
			return err
		}
		if len(reasons) > 0 {
			return model.ErrStoreActionUnavailable(reasons, model.StoreActionRequeryKYC)
		}
		now := s.d.Now().UTC()
		if _, err := q.SupersedePendingKYCRegistrationChecks(ctx, store.SupersedePendingKYCRegistrationChecksParams{ApplicationID: in.ApplicationID, Now: &now}); err != nil {
			return err
		}
		row2, err := s.requestRegistryCheck(ctx, q, in.ApplicationID, model.RegistrationRequestAdminRequery, &in.AdminID, now)
		if err != nil {
			return err
		}
		out = toPendingCheck(row2)
		return nil
	})
	return out, err
}

func (s *Service) SweepRegistryChecks(ctx context.Context) (expired int64, resynced int, err error) {
	now := s.d.Now().UTC()
	q := store.New(s.d.DB.Conn(ctx))
	expired, err = q.ExpireKYCRegistrationChecks(ctx, store.ExpireKYCRegistrationChecksParams{Now: &now, DeadlineBefore: now.Add(registrySweepInterval)})
	if err != nil {
		return 0, 0, err
	}
	if expired > 0 {
		s.d.Logger.WarnContext(ctx, "seller.registry_checks_expired", "count", expired)
	}
	ids, err := q.KYCRegistrationChecksToResync(ctx, store.KYCRegistrationChecksToResyncParams{IdleBefore: now.Add(-registryResyncIdle), BatchSize: registrySweepBatch})
	if err != nil {
		return expired, 0, err
	}
	for _, id := range ids {
		var inserted bool
		if err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			inserted, err = s.enqueueRegistryCheck(ctx, id)
			return err
		}); err != nil {
			return expired, resynced, err
		}
		if inserted {
			resynced++
		}
	}
	return expired, resynced, nil
}

type RegistrySweepArgs struct{}

func (RegistrySweepArgs) Kind() string { return "seller.kyc_registry_sweep" }

func (RegistrySweepArgs) InsertOpts() river.InsertOpts {
	return jobs.SweepOpts(registrySweepInterval / 2)
}

type registrySweepWorker struct {
	river.WorkerDefaults[RegistrySweepArgs]
	service *Service
}

func (w *registrySweepWorker) Work(ctx context.Context, _ *river.Job[RegistrySweepArgs]) error {
	_, _, err := w.service.SweepRegistryChecks(ctx)
	return err
}

func (w *registrySweepWorker) Timeout(*river.Job[RegistrySweepArgs]) time.Duration {
	return 2 * time.Minute
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(registrySweepInterval),
		func() (river.JobArgs, *river.InsertOpts) { return RegistrySweepArgs{}, nil },
		&river.PeriodicJobOpts{ID: "seller.kyc_registry_sweep", RunOnStart: true},
	)}
}

func (s *Service) LookupRegistration(ctx context.Context, taxID string) (model.Registration, bool, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return model.Registration{}, false, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "registry lookup must run outside a transaction")
	}
	callCtx, cancel := context.WithTimeout(ctx, registryCallTimeout)
	defer cancel()
	src, found, err := s.d.Registry.Lookup(callCtx, taxID)
	switch {
	case errors.Is(err, gcis.ErrUnavailable):
		return model.Registration{}, false, apperr.ForUser(apperr.KindUnavailable, sellertext.KycRegistryUnavailable(uitext.LocaleFrom(ctx)))
	case err != nil:
		return model.Registration{}, false, err
	case !found:
		return model.Registration{}, false, nil
	}
	return model.NewRegistration(src), true, nil
}

type registryClaim struct {
	check   store.ClaimKYCRegistrationCheckRow
	subject model.RegistrationSubject
}

func (s *Service) RunRegistryCheck(ctx context.Context, checkID uuid.UUID, final bool) error {
	claim, ok, err := s.claimRegistryCheck(ctx, checkID)
	if err != nil || !ok {
		return err
	}
	if !s.d.Now().UTC().Before(claim.check.DeadlineAt) {
		s.d.Logger.WarnContext(ctx, "seller.registry_check_deadline_passed", "check_id", checkID, "deadline", claim.check.DeadlineAt)
		return s.writeRegistryResult(ctx, claim, model.RegistrationUnavailable, model.Registration{})
	}
	taxID := *claim.check.TaxID
	callCtx, cancel := context.WithTimeout(ctx, registryCallTimeout)
	src, found, lookupErr := s.d.Registry.Lookup(callCtx, taxID)
	cancel()
	switch {
	case errors.Is(lookupErr, gcis.ErrInvalidTaxID):
		s.d.Logger.ErrorContext(ctx, "seller.registry_tax_id_refused", "check_id", checkID)
		return s.writeRegistryResult(ctx, claim, model.RegistrationUnavailable, model.Registration{})
	case lookupErr != nil:
		if !final {
			return fmt.Errorf("seller：登記資料來源這次沒有給出答案，稍後重試：%w", lookupErr)
		}
		s.d.Logger.WarnContext(ctx, "seller.registry_check_retries_exhausted", "check_id", checkID, "error", lookupErr)
		return s.writeRegistryResult(ctx, claim, model.RegistrationUnavailable, model.Registration{})
	case !found:
		return s.writeRegistryResult(ctx, claim, model.RegistrationNotFound, model.Registration{})
	}
	return s.writeRegistryResult(ctx, claim, model.RegistrationFound, model.NewRegistration(src))
}

func (s *Service) claimRegistryCheck(ctx context.Context, checkID uuid.UUID) (out registryClaim, ok bool, err error) {
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		out, ok = registryClaim{}, false
		q := store.New(s.d.DB.Conn(ctx))
		row, err := q.ClaimKYCRegistrationCheck(ctx, checkID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Outcome != string(model.RegistrationPending) {
			return nil
		}
		current := row.ApplicationStatus == string(model.KYCStatusSubmitted) && row.ApplicationSubmissionSeq == row.CheckSubmissionSeq &&
			!row.Superseded && row.SellerType == string(model.KYCCompany) && row.TaxID != nil
		if !current {
			s.d.Logger.InfoContext(ctx, "seller.registry_check_superseded", "check_id", checkID, "application_status", row.ApplicationStatus)
			now := s.d.Now().UTC()
			_, err := q.CompleteKYCRegistrationCheck(ctx, store.CompleteKYCRegistrationCheckParams{
				CheckID: checkID, Outcome: string(model.RegistrationCancelled), QueriedAt: &now, MismatchedFields: []string{}, UnverifiableFields: []string{},
			})
			return err
		}
		out = registryClaim{check: row, subject: model.RegistrationSubject{
			CompanyName: row.CompanyName,
			Address: model.AddressColumns{
				RegionCode: row.CompanyRegionCode, PostalCode: row.CompanyPostalCode, AdministrativeArea: row.CompanyAdministrativeArea,
				Locality: row.CompanyLocality, AddressLine1: row.CompanyAddressLine1, AddressLine2: row.CompanyAddressLine2,
			}.Address(),
			RegisterDate: row.CompanyRegisterDate,
		}}
		ok = true
		return nil
	})
	return out, ok, err
}

func (s *Service) writeRegistryResult(ctx context.Context, claim registryClaim, outcome model.RegistrationOutcome, reg model.Registration) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), registryWriteTimeout)
	defer cancel()
	now := s.d.Now().UTC()
	params := store.CompleteKYCRegistrationCheckParams{
		CheckID: claim.check.CheckID, Outcome: string(outcome), QueriedAt: &now, MismatchedFields: []string{}, UnverifiableFields: []string{},
	}
	if outcome == model.RegistrationFound {
		params.TaxID, params.Name, params.AddressText = &reg.TaxID, &reg.Name, &reg.Address
		c := model.ColumnsOf(reg.Postal)
		params.RegionCode, params.PostalCode, params.AdministrativeArea = c.RegionCode, c.PostalCode, c.AdministrativeArea
		params.Locality, params.AddressLine1, params.AddressLine2 = c.Locality, c.AddressLine1, c.AddressLine2
		params.SetupDate = dateOrNil(reg.SetupDate)
		if reg.OrganizationType != "" {
			params.OrganizationType = &reg.OrganizationType
		}
		status := string(reg.Status)
		params.Status, params.StatusText = &status, &reg.StatusText
		params.SuspendedFrom, params.SuspendedUntil = dateOrNil(reg.SuspendedFrom), dateOrNil(reg.SuspendedUntil)
		params.MismatchedFields, params.UnverifiableFields = model.CompareRegistration(claim.subject, reg)
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := store.New(s.d.DB.Conn(ctx)).CompleteKYCRegistrationCheck(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
}

func dateOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

type registryCheckWorker struct {
	river.WorkerDefaults[RegistryCheckArgs]
	service *Service
}

func (w *registryCheckWorker) Work(ctx context.Context, job *river.Job[RegistryCheckArgs]) error {
	return w.service.RunRegistryCheck(ctx, job.Args.CheckID, job.Attempt >= job.MaxAttempts)
}

func (w *registryCheckWorker) Timeout(*river.Job[RegistryCheckArgs]) time.Duration {
	return registryJobTimeout
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &registryCheckWorker{service: s})
	river.AddWorker(workers, &registrySweepWorker{service: s})
}

func toRegistrationCheck(row store.SellerKycRegistrationCheck) model.RegistrationCheck {
	out := model.RegistrationCheck{
		ID: row.CheckID, Seq: row.Seq, RequestedAt: row.RequestedAt, Outcome: model.RegistrationOutcome(row.Outcome), QueriedAt: row.QueriedAt,
		MismatchedFields: row.MismatchedFields, UnverifiableFields: row.UnverifiableFields,
	}
	if out.Outcome != model.RegistrationFound {
		return out
	}
	reg := &model.Registration{
		TaxID: deref(row.TaxID), Name: deref(row.Name), Address: deref(row.AddressText),
		OrganizationType: deref(row.OrganizationType), Status: model.RegistrationStatus(deref(row.Status)), StatusText: deref(row.StatusText),
		Postal: model.AddressColumns{
			RegionCode: row.RegionCode, PostalCode: row.PostalCode, AdministrativeArea: row.AdministrativeArea,
			Locality: row.Locality, AddressLine1: row.AddressLine1, AddressLine2: row.AddressLine2,
		}.Address(),
	}
	if row.SetupDate != nil {
		reg.SetupDate = *row.SetupDate
	}
	if row.SuspendedFrom != nil {
		reg.SuspendedFrom = *row.SuspendedFrom
	}
	if row.SuspendedUntil != nil {
		reg.SuspendedUntil = *row.SuspendedUntil
	}
	out.Registration = reg
	return out
}

func toPendingCheck(row store.SellerKycRegistrationCheck) model.RegistrationCheck {
	deadline := row.DeadlineAt
	return model.RegistrationCheck{ID: row.CheckID, Seq: row.Seq, RequestedAt: row.RequestedAt, Outcome: model.RegistrationPending, Deadline: &deadline}
}

type shownCheck struct {
	row *store.SellerKycRegistrationCheck
}

func (c shownCheck) seq() int64 {
	if c.row == nil {
		return 0
	}
	return c.row.Seq
}

func (c shownCheck) id() *uuid.UUID {
	if c.row == nil {
		return nil
	}
	return &c.row.CheckID
}

func (s *Service) latestCheck(ctx context.Context, q *store.Queries, row store.SellerKycApplication) (shownCheck, error) {
	if row.SellerType != string(model.KYCCompany) {
		return shownCheck{}, nil
	}
	check, err := q.LatestCompletedKYCRegistrationCheck(ctx, row.ApplicationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return shownCheck{}, nil
	}
	if err != nil {
		return shownCheck{}, err
	}
	return shownCheck{row: &check}, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
