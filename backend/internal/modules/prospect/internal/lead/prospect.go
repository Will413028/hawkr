package lead

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	defaultTaxIDBatch = 500
)

type Stores interface {
	CurrentStoreExists(ctx context.Context, storeID ids.StoreID) (bool, error)
	TaxIDStores(ctx context.Context, taxIDs []string) ([]seller.TaxIDStore, error)
}

type Deps struct {
	DB     *db.DB
	Stores Stores
	Media  model.Media
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type Service struct {
	d          Deps
	taxIDBatch int32
}

func New(d Deps) *Service {
	return &Service{d: d, taxIDBatch: defaultTaxIDBatch}
}

func (s *Service) SetTaxIDBatch(batch int32) { s.taxIDBatch = batch }

func errVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "prospect was modified")
}

func errNotFound() error { return apperr.ForUser(apperr.KindNotFound, text.NotFound()) }

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound()
	}
	return err
}

func uniqueViolation(err error) (string, bool) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return pg.ConstraintName, true
	}
	return "", false
}

func conflictError(err error) error {
	if name, ok := uniqueViolation(err); ok && name == "prospects_converted_store" {
		return apperr.ForUser(apperr.KindAlreadyExists, text.StoreClaimed())
	}
	return err
}

func toProspect(row store.ProspectProspect) model.Prospect {
	return model.Prospect{
		ID: row.ProspectID, Version: row.Version, DisplayName: row.DisplayName, VendorType: model.VendorType(row.VendorType),
		Status: model.ProspectStatus(row.Status), OutreachStatus: model.OutreachStatus(row.OutreachStatus), TaxID: row.TaxID,
		ConvertedStore: row.ConvertedStoreID, ConvertedAt: row.ConvertedAt, MergedInto: row.MergedInto,
		Category: row.Category, Region: row.Region, ProductSummary: row.ProductSummary, Positioning: row.Positioning,
		ResearchSummary: row.ResearchSummary, PriorityLetter: row.PriorityLetter, PriorityStars: row.PriorityStars,
		LogoKey: row.LogoKey, LogoSourceURL: row.LogoSourceUrl, CoverKey: row.CoverKey, CoverSourceURL: row.CoverSourceUrl,
		CreatedByAdminID: row.CreatedByAdminID, UpdatedByAdminID: row.UpdatedByAdminID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toProspects(rows []store.ProspectProspect) []model.Prospect {
	out := make([]model.Prospect, len(rows))
	for i, row := range rows {
		out[i] = toProspect(row)
	}
	return out
}

func load(ctx context.Context, q *store.Queries, row store.ProspectProspect) (model.Prospect, error) {
	p := toProspect(row)
	var err error
	if p.Contacts, err = loadContacts(ctx, q, row.ProspectID); err != nil {
		return model.Prospect{}, err
	}
	if p.CategoryIDs, err = q.ProspectCategories(ctx, row.ProspectID); err != nil {
		return model.Prospect{}, err
	}
	return p, nil
}

func (s *Service) Create(ctx context.Context, in model.CreateProspectInput) (model.Prospect, error) {
	if err := model.NonNil(in.AdminID); err != nil {
		return model.Prospect{}, err
	}
	if err := model.NonNil(in.ConfirmedDistinct...); err != nil {
		return model.Prospect{}, err
	}
	fields := in.Fields
	if err := model.NormalizeProspect(&fields, true); err != nil {
		return model.Prospect{}, err
	}
	categories, err := model.NormalizeCategoryIDs(in.CategoryIDs)
	if err != nil {
		return model.Prospect{}, err
	}
	contacts, err := model.NormalizeContacts(in.Contacts)
	if err != nil {
		return model.Prospect{}, err
	}
	var out model.Prospect
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if holder, held, err := taxIDHolder(ctx, q, ids.ProspectID{}, fields.TaxID); err != nil {
			return err
		} else if held {
			return errTaxIDHeld(holder, opCreate)
		}
		confirmed, err := resolveMatches(ctx, q, ids.ProspectID{}, model.ContactMatchKeys(contacts), in.ConfirmedDistinct)
		if err != nil {
			return err
		}
		now := s.d.Now().UTC()
		row, err := q.CreateProspect(ctx, store.CreateProspectParams{
			ProspectID:  ids.New[ids.ProspectID](s.d.NewID),
			DisplayName: fields.DisplayName, VendorType: string(fields.VendorType), OutreachStatus: string(fields.OutreachStatus),
			TaxID: fields.TaxID, Category: fields.Category, Region: fields.Region,
			ProductSummary: fields.ProductSummary, Positioning: fields.Positioning, ResearchSummary: fields.ResearchSummary,
			PriorityLetter: fields.PriorityLetter, PriorityStars: fields.PriorityStars, AdminID: &in.AdminID, Now: now,
		})
		if err != nil {
			return err
		}
		if err := addContacts(ctx, q, row.ProspectID, contacts); err != nil {
			return err
		}
		if err := q.AddProspectCategories(ctx, store.AddProspectCategoriesParams{ProspectID: row.ProspectID, CategoryIds: categories}); err != nil {
			return err
		}
		if err := confirmDistinct(ctx, q, row.ProspectID, in.AdminID, now, confirmed); err != nil {
			return err
		}
		out, err = load(ctx, q, row)
		return err
	})
	if err != nil {
		return model.Prospect{}, conflictError(err)
	}
	return out, nil
}

func (s *Service) Preview(ctx context.Context, in model.ProspectPreviewInput) ([]model.ProspectMatch, error) {
	for _, c := range in.Contacts {
		if !slices.Contains(model.ContactKindValues(), c.Kind) {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "contact kind is invalid").On("Contacts")
		}
	}
	q := store.New(s.d.DB.Conn(ctx))
	type found struct {
		tier      model.ProspectMatchTier
		matchedOn []model.MatchReason
	}
	byID := map[ids.ProspectID]*found{}
	note := func(id ids.ProspectID, tier model.ProspectMatchTier, on model.MatchReason) {
		f := byID[id]
		if f == nil {
			f = &found{tier: tier}
			byID[id] = f
		}
		if tierRank(tier) < tierRank(f.tier) {
			f.tier = tier
		}
		f.matchedOn = append(f.matchedOn, on)
	}
	if taxID := model.Text(in.TaxID); taxID != nil {
		holder, err := q.LiveProspectByTaxID(ctx, taxID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return nil, err
		default:
			note(holder.ProspectID, model.MatchTaxID, model.ReasonTaxID)
		}
	}
	holders, err := sharedHolders(ctx, q, ids.ProspectID{}, model.ContactMatchKeys(in.Contacts))
	if err != nil {
		return nil, err
	}
	for _, h := range holders {
		kind, _, _ := strings.Cut(h.MatchKey, ":")
		note(h.ProspectID, model.MatchContact, model.MatchReason(kind))
	}
	if name := trimtext.Trim(in.DisplayName); name != "" {
		named, err := q.ProspectsByName(ctx, name)
		if err != nil {
			return nil, err
		}
		for _, row := range named {
			note(row.ProspectID, model.MatchName, model.ReasonName)
		}
	}
	matched := make([]ids.ProspectID, 0, len(byID))
	for id := range byID {
		matched = append(matched, id)
	}
	rows, err := q.ProspectsByIDs(ctx, ids.UUIDs(matched))
	if err != nil {
		return nil, err
	}
	out := make([]model.ProspectMatch, 0, len(rows))
	for _, row := range rows {
		f := byID[row.ProspectID]
		out = append(out, model.ProspectMatch{Prospect: toProspect(row), Tier: f.tier, MatchedOn: f.matchedOn})
	}
	slices.SortStableFunc(out, func(a, b model.ProspectMatch) int { return tierRank(a.Tier) - tierRank(b.Tier) })
	return out, nil
}

func tierRank(t model.ProspectMatchTier) int {
	switch t {
	case model.MatchTaxID:
		return 0
	case model.MatchContact:
		return 1
	case model.MatchName:
	}
	return 2
}

func (s *Service) Get(ctx context.Context, id ids.ProspectID) (model.Prospect, error) {
	if err := model.NonNil(id); err != nil {
		return model.Prospect{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.ProspectByID(ctx, id)
	if err != nil {
		return model.Prospect{}, notFound(err)
	}
	return load(ctx, q, row)
}

func (s *Service) List(ctx context.Context, in model.ProspectListInput) (model.ProspectPage, error) {
	size, err := pagination.PageSize(in.PageSize, 20, 100)
	if err != nil {
		return model.ProspectPage{}, err
	}
	params := store.ListProspectsParams{KeywordPattern: model.LikePattern(in.Keyword), PageSize: size + 1}
	if in.Status != nil {
		if !slices.Contains(model.ProspectStatusValues(), *in.Status) {
			return model.ProspectPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "status is invalid").On("Status")
		}
		params.Status = ptr(string(*in.Status))
	}
	if in.OutreachStatus != nil {
		if !slices.Contains(model.OutreachStatusValues(), *in.OutreachStatus) {
			return model.ProspectPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "outreach status is invalid").On("OutreachStatus")
		}
		params.OutreachStatus = ptr(string(*in.OutreachStatus))
	}
	if in.VendorType != nil {
		if !slices.Contains(model.VendorTypeValues(), *in.VendorType) {
			return model.ProspectPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "vendor type is invalid").On("VendorType")
		}
		params.VendorType = ptr(string(*in.VendorType))
	}
	params.Category, params.Region = model.Text(in.Category), model.Text(in.Region)
	if in.After != nil {
		params.AfterUpdatedAt, params.AfterID = &in.After.UpdatedAt, ids.UUIDPtr(&in.After.ProspectID)
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListProspects(ctx, params)
	if err != nil {
		return model.ProspectPage{}, err
	}
	hasMore := len(rows) > int(size)
	if hasMore {
		rows = rows[:size]
	}
	page := model.ProspectPage{Items: toProspects(rows)}
	if hasMore {
		last := page.Items[len(page.Items)-1]
		page.Next = &model.ProspectCursor{UpdatedAt: last.UpdatedAt, ProspectID: last.ID}
	}
	return page, nil
}

func ptr[T any](v T) *T { return &v }

type updatePlan struct {
	row               store.ProspectProspect
	fields            model.ProspectFields
	contacts          []model.ContactPoint
	contactsChanged   bool
	categories        []string
	categoriesChanged bool
	confirmed         []ids.ProspectID
	noop              bool
}

func planUpdate(ctx context.Context, q *store.Queries, row store.ProspectProspect, in model.UpdateProspectInput, contacts *[]model.ContactPoint, categories []string) (updatePlan, error) {
	if row.Status != string(model.ProspectStatusActive) {
		return updatePlan{}, apperr.ForUser(apperr.KindFailedPrecondition, text.UpdateActiveOnly())
	}
	if row.Version != in.ExpectedVersion {
		return updatePlan{}, errVersionConflict()
	}
	before := model.ProspectFieldsFor(toProspect(row))
	fields := model.MergeProspect(before, in)
	if err := model.NormalizeProspect(&fields, true); err != nil {
		return updatePlan{}, err
	}
	plan := updatePlan{row: row, fields: fields}
	existingContacts, err := loadContacts(ctx, q, row.ProspectID)
	if err != nil {
		return updatePlan{}, err
	}
	if contacts != nil {
		plan.contacts = *contacts
		plan.contactsChanged = !model.SameContacts(existingContacts, *contacts)
	}
	existingCategories, err := q.ProspectCategories(ctx, row.ProspectID)
	if err != nil {
		return updatePlan{}, err
	}
	plan.categories = categories
	plan.categoriesChanged = in.CategoryIDs != nil && !slices.Equal(existingCategories, categories)
	if reflect.DeepEqual(fields, before) && !plan.contactsChanged && !plan.categoriesChanged && in.Logo == nil && in.Cover == nil {
		plan.noop = true
		return plan, nil
	}
	if !reflect.DeepEqual(fields.TaxID, before.TaxID) {
		if holder, held, err := taxIDHolder(ctx, q, row.ProspectID, fields.TaxID); err != nil {
			return updatePlan{}, err
		} else if held {
			return updatePlan{}, errTaxIDHeld(holder, opUpdate)
		}
	}
	if plan.contactsChanged {
		if plan.confirmed, err = resolveMatches(ctx, q, row.ProspectID, model.ContactMatchKeys(plan.contacts), in.ConfirmedDistinct); err != nil {
			return updatePlan{}, err
		}
	}
	return plan, nil
}

func (s *Service) Update(ctx context.Context, in model.UpdateProspectInput) (model.Prospect, error) {
	if err := cmp.Or(model.NonNil(in.ProspectID), model.NonNil(in.AdminID)); err != nil {
		return model.Prospect{}, err
	}
	if err := model.NonNil(in.ConfirmedDistinct...); err != nil {
		return model.Prospect{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Prospect{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	var categories []string
	if in.CategoryIDs != nil {
		var err error
		if categories, err = model.NormalizeCategoryIDs(*in.CategoryIDs); err != nil {
			return model.Prospect{}, err
		}
	}
	var contacts *[]model.ContactPoint
	if in.Contacts != nil {
		normalized, err := model.NormalizeContacts(*in.Contacts)
		if err != nil {
			return model.Prospect{}, err
		}
		contacts = &normalized
	}
	uploads, err := parseUploads(in)
	if err != nil {
		return model.Prospect{}, err
	}
	var out model.Prospect
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := lockOne(ctx, q, in.ProspectID)
		if err != nil {
			return err
		}
		plan, err := planUpdate(ctx, q, locked, in, contacts, categories)
		if err != nil {
			return err
		}
		if plan.noop {
			out, err = load(ctx, q, locked)
			return err
		}
		if err := s.confirmUploads(ctx, in.AdminID, uploads); err != nil {
			return err
		}
		fields, now := plan.fields, s.d.Now().UTC()
		params := store.UpdateProspectParams{
			ProspectID: locked.ProspectID, ExpectedVersion: in.ExpectedVersion,
			DisplayName: fields.DisplayName, VendorType: string(fields.VendorType), OutreachStatus: string(fields.OutreachStatus),
			TaxID: fields.TaxID, Category: fields.Category, Region: fields.Region,
			ProductSummary: fields.ProductSummary, Positioning: fields.Positioning, ResearchSummary: fields.ResearchSummary,
			PriorityLetter: fields.PriorityLetter, PriorityStars: fields.PriorityStars,
			AdminID: &in.AdminID, Now: now,
		}
		for _, u := range uploads {
			u.kind.set(&params, u)
		}
		updated, err := q.UpdateProspect(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict()
		}
		if err != nil {
			return err
		}
		if plan.contactsChanged {
			if err := replaceContacts(ctx, q, locked.ProspectID, plan.contacts); err != nil {
				return err
			}
		}
		if plan.categoriesChanged {
			if err := q.ClearProspectCategories(ctx, locked.ProspectID); err != nil {
				return err
			}
			if err := q.AddProspectCategories(ctx, store.AddProspectCategoriesParams{ProspectID: locked.ProspectID, CategoryIds: plan.categories}); err != nil {
				return err
			}
		}
		if err := confirmDistinct(ctx, q, locked.ProspectID, in.AdminID, now, plan.confirmed); err != nil {
			return err
		}
		if len(uploads) > 0 {
			retired := media.RetiredAssets(
				media.AssetIDs(logoKind.assetOf(locked), coverKind.assetOf(locked)),
				media.AssetIDs(logoKind.assetOf(updated), coverKind.assetOf(updated)))
			if len(retired) > 0 {
				if err := s.d.Media.MarkDeleted(ctx, retired); err != nil {
					return err
				}
			}
		}
		out, err = load(ctx, q, updated)
		return err
	})
	if err != nil {
		return model.Prospect{}, err
	}
	return out, nil
}

func lockOne(ctx context.Context, q *store.Queries, id ids.ProspectID) (store.ProspectProspect, error) {
	rows, err := q.LockProspects(ctx, ids.UUIDs([]ids.ProspectID{id}))
	if err != nil {
		return store.ProspectProspect{}, err
	}
	if len(rows) == 0 {
		return store.ProspectProspect{}, errNotFound()
	}
	return rows[0], nil
}
