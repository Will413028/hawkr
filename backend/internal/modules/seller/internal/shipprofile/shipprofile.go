package shipprofile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Products interface {
	ProfileUsage(ctx context.Context, storeID int64) (map[int64]int64, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Products Products
	Now      func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.DB == nil || d.Events == nil || d.Products == nil || d.Now == nil {
		panic("shipprofile: missing dependency")
	}
	return &Service{d: d}
}

const nameKey = "shipping_profiles_store_name_key"

func (s *Service) List(ctx context.Context, storeID int64) ([]model.ShippingProfile, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.ShippingProfilesByStore(ctx, storeID)
	if err != nil {
		return nil, err
	}
	return assemble(ctx, q, rows)
}

func (s *Service) Get(ctx context.Context, storeID, profileID int64) (model.ShippingProfile, error) {
	if err := model.Positive(storeID, profileID); err != nil {
		return model.ShippingProfile{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.ShippingProfile(ctx, store.ShippingProfileParams{StoreID: storeID, ProfileID: profileID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ShippingProfile{}, errNotFound(ctx)
	}
	if err != nil {
		return model.ShippingProfile{}, err
	}
	out, err := assemble(ctx, q, []store.SellerShippingProfile{row})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	return out[0], nil
}

func (s *Service) Usage(ctx context.Context, storeID int64) (map[int64]int64, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	return s.d.Products.ProfileUsage(ctx, storeID)
}

func (s *Service) Configured(ctx context.Context, storeID int64) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ShippingProfileConfigured(ctx, storeID)
}

func (s *Service) InStore(ctx context.Context, storeID, profileID int64) (bool, error) {
	if err := model.Positive(storeID, profileID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ShippingProfileInStore(ctx, store.ShippingProfileInStoreParams{StoreID: storeID, ProfileID: profileID})
}

func assemble(ctx context.Context, q *store.Queries, rows []store.SellerShippingProfile) ([]model.ShippingProfile, error) {
	if len(rows) == 0 {
		return []model.ShippingProfile{}, nil
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ProfileID
	}
	zones, err := q.ShippingZonesByProfiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	members, err := q.ShippingZoneMembersByProfiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	rates, err := q.ShippingRatesByProfiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	membersOf := map[int64][]shipzone.Member{}
	for _, m := range members {
		membersOf[m.ZoneID] = append(membersOf[m.ZoneID], shipzone.Member{RegionCode: m.RegionCode, AdministrativeArea: m.AdministrativeArea, Locality: m.Locality})
	}
	ratesOf := map[int64][]shipzone.Rate{}
	for _, r := range rates {
		ratesOf[r.ZoneID] = append(ratesOf[r.ZoneID], shipzone.Rate{
			OptionID: r.OptionID, Kind: shipzone.RateKind(r.Kind), Currency: r.Currency, Amount: r.Amount,
			AdditionalItemAmount: r.AdditionalItemAmount, FreeShippingThreshold: r.FreeShippingThreshold,
			TransitDaysMin: r.TransitDaysMin, TransitDaysMax: r.TransitDaysMax,
		})
	}
	zonesOf := map[int64][]shipzone.Zone{}
	for _, z := range zones {
		zonesOf[z.ProfileID] = append(zonesOf[z.ProfileID], shipzone.Zone{
			ID: z.ZoneID, Name: z.Name, IsRestOfWorld: z.IsRestOfWorld,
			Members: membersOf[z.ZoneID], Rates: ratesOf[z.ZoneID],
		})
	}
	out := make([]model.ShippingProfile, len(rows))
	for i, r := range rows {
		out[i] = model.ShippingProfile{
			Profile: shipzone.Profile{
				ID: r.ProfileID, StoreID: r.StoreID, Name: r.Name, IsDefault: r.IsDefault, HandlingDays: r.HandlingDays, Version: r.Version, Zones: zonesOf[r.ProfileID],
			},
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
	}
	return out, nil
}

func (s *Service) Quote(ctx context.Context, storeID int64, lines []model.QuoteLine, dest postaladdr.Address) (model.ShippingQuote, error) {
	if err := model.Positive(storeID); err != nil {
		return model.ShippingQuote{}, err
	}
	l := uitext.LocaleFrom(ctx)
	if len(lines) == 0 {
		return model.ShippingQuote{}, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeQuantityInvalid(l)).On("lines")
	}
	var out model.ShippingQuote
	read := func(ctx context.Context) error {
		var err error
		out, err = s.quote(ctx, l, storeID, lines, dest)
		return err
	}
	var err error
	if _, inTx := db.TxFrom(ctx); inTx {
		err = read(ctx)
	} else {
		err = s.d.DB.InReadSnapshot(ctx, read)
	}
	if err != nil {
		return model.ShippingQuote{}, err
	}
	return out, nil
}

func (s *Service) quote(ctx context.Context, l uitext.Locale, storeID int64, lines []model.QuoteLine, dest postaladdr.Address) (model.ShippingQuote, error) {
	q := store.New(s.d.DB.Conn(ctx))
	defaultID, err := q.DefaultShippingProfileID(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the store has no default shipping profile").WithReason(apperr.ReasonShippingFeeNotConfigured)
	}
	if err != nil {
		return model.ShippingQuote{}, err
	}
	groups, err := groupLines(l, defaultID, lines)
	if err != nil {
		return model.ShippingQuote{}, err
	}
	ids := make([]int64, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	rows, err := q.ShippingProfilesByStore(ctx, storeID)
	if err != nil {
		return model.ShippingQuote{}, err
	}
	var wanted []store.SellerShippingProfile
	for _, r := range rows {
		if _, ok := groups[r.ProfileID]; ok {
			wanted = append(wanted, r)
		}
	}
	if len(wanted) != len(ids) {
		return model.ShippingQuote{}, errNotFound(ctx)
	}
	profiles, err := assemble(ctx, q, wanted)
	if err != nil {
		return model.ShippingQuote{}, err
	}
	options, err := q.StoreShippingOptions(ctx, storeID)
	if err != nil {
		return model.ShippingQuote{}, err
	}
	return priceProfiles(l, profiles, groups, dest, options)
}

type group struct {
	quantity int32
	subtotal int64
}

func groupLines(l uitext.Locale, defaultID int64, lines []model.QuoteLine) (map[int64]*group, error) {
	groups := map[int64]*group{}
	for _, line := range lines {
		id := defaultID
		if line.ShippingProfileID != nil {
			id = *line.ShippingProfileID
		}
		if line.Quantity < 1 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeQuantityInvalid(l)).On("quantity")
		}
		if line.Subtotal < 0 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeSubtotalNegative(l)).On("subtotal")
		}
		g := groups[id]
		if g == nil {
			g = &group{}
			groups[id] = g
		}
		g.quantity += line.Quantity
		g.subtotal += line.Subtotal
	}
	return groups, nil
}

func priceProfiles(l uitext.Locale, profiles []model.ShippingProfile, groups map[int64]*group, dest postaladdr.Address, options []store.StoreShippingOptionsRow) (model.ShippingQuote, error) {
	slices.SortFunc(profiles, func(a, b model.ShippingProfile) int { return int(a.ID - b.ID) })
	names := make(map[int64]string, len(options))
	for _, o := range options {
		names[o.OptionID] = o.Name
	}
	out := model.ShippingQuote{}
	offers := make([]map[int64]model.ProfileQuote, len(profiles))
	for i, p := range profiles {
		zone, err := shipzone.Resolve(p.Profile, dest)
		if err != nil {
			return model.ShippingQuote{}, err
		}
		if len(zone.Rates) == 0 {
			return model.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "destination is not served by the shipping profile").WithReason(apperr.ReasonDestinationNotServed)
		}
		g := groups[p.ID]
		offers[i] = make(map[int64]model.ProfileQuote, len(zone.Rates))
		for _, r := range zone.Rates {
			rq, err := model.QuoteRate(l, r, g.quantity, g.subtotal)
			if err != nil {
				return model.ShippingQuote{}, err
			}
			if out.Currency == "" {
				out.Currency = r.Currency
			}
			offers[i][r.OptionID] = model.ProfileQuote{
				ProfileID: p.ID, ProfileVersion: p.Version, ZoneName: zone.Name, IsRestOfWorld: zone.IsRestOfWorld,
				OptionID: r.OptionID, OptionName: names[r.OptionID], Kind: r.Kind,
				Fee: rq.Fee, FreeShippingRemaining: rq.FreeShippingRemaining, HandlingDays: p.HandlingDays,
				TransitDaysMin: r.TransitDaysMin, TransitDaysMax: r.TransitDaysMax, Currency: r.Currency,
			}
		}
		out.HandlingDays = max(out.HandlingDays, p.HandlingDays)
	}
	for _, o := range options {
		everywhere := true
		for _, offer := range offers {
			if _, ok := offer[o.OptionID]; !ok {
				everywhere = false
				break
			}
		}
		if !everywhere {
			continue
		}
		oq := model.OptionQuote{Handle: strconv.FormatInt(o.OptionID, 10), OptionID: o.OptionID, Name: o.Name}
		for _, offer := range offers {
			pq := offer[o.OptionID]
			oq.Fee += pq.Fee
			oq.Profiles = append(oq.Profiles, pq)
		}
		out.Options = append(out.Options, oq)
	}
	if len(out.Options) > 0 {
		return out, nil
	}
	combined := model.OptionQuote{Handle: model.CombinedOptionHandle, Combined: true, Name: sellertext.ShippingFeeCombinedOptionName(l).String()}
	for _, offer := range offers {
		var cheapest *model.ProfileQuote
		for _, o := range options {
			pq, ok := offer[o.OptionID]
			if ok && (cheapest == nil || pq.Fee < cheapest.Fee) {
				cheapest = &pq
			}
		}
		if cheapest == nil {
			return model.ShippingQuote{}, errors.New("shipprofile: a profile offers an option the store does not have")
		}
		combined.Fee += cheapest.Fee
		combined.Profiles = append(combined.Profiles, *cheapest)
	}
	out.Options = []model.OptionQuote{combined}
	return out, nil
}

func (s *Service) Create(ctx context.Context, in model.ShippingProfileInput) (model.ShippingProfile, error) {
	if err := model.Positive(in.StoreID); err != nil {
		return model.ShippingProfile{}, err
	}
	var saved int64
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now, err := s.beginWrite(ctx, q, in)
		if err != nil {
			return err
		}
		l := uitext.LocaleFrom(ctx)
		count, err := q.CountShippingProfiles(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if count >= model.MaxProfilesPerStore {
			return apperr.ForUser(apperr.KindFailedPrecondition, sellertext.ShippingFeeProfileLimit(l))
		}
		if count == 0 && !in.IsDefault {
			return apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeDefaultRequired(l)).On("IsDefault")
		}
		if in.IsDefault {
			if _, err := q.DemoteDefaultShippingProfile(ctx, store.DemoteDefaultShippingProfileParams{StoreID: in.StoreID, ProfileID: 0, Now: now}); err != nil {
				return err
			}
		}
		row, err := q.InsertShippingProfile(ctx, store.InsertShippingProfileParams{StoreID: in.StoreID, Name: in.Name, IsDefault: in.IsDefault, HandlingDays: in.HandlingDays, Now: now})
		if err != nil {
			return mapWriteError(ctx, err)
		}
		saved = row.ProfileID
		return writeZones(ctx, q, row.ProfileID, in.Zones)
	})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	return s.Get(ctx, in.StoreID, saved)
}

func (s *Service) Update(ctx context.Context, in model.ShippingProfileInput) (model.ShippingProfile, error) {
	if err := model.Positive(in.StoreID, in.ProfileID); err != nil {
		return model.ShippingProfile{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.ShippingProfile{}, apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeVersionInvalid(uitext.LocaleFrom(ctx))).On("ExpectedVersion")
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now, err := s.beginWrite(ctx, q, in)
		if err != nil {
			return err
		}
		existing, err := q.ShippingProfile(ctx, store.ShippingProfileParams{StoreID: in.StoreID, ProfileID: in.ProfileID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound(ctx)
		}
		if err != nil {
			return err
		}
		if existing.Version != in.ExpectedVersion {
			return errVersionConflict()
		}
		if existing.IsDefault && !in.IsDefault {
			return apperr.ForUser(apperr.KindInvalidInput, sellertext.ShippingFeeDefaultRequired(uitext.LocaleFrom(ctx))).On("IsDefault")
		}
		loaded, err := assemble(ctx, q, []store.SellerShippingProfile{existing})
		if err != nil {
			return err
		}
		if sameContent(loaded[0], in) {
			return nil
		}
		if in.IsDefault && !existing.IsDefault {
			if _, err := q.DemoteDefaultShippingProfile(ctx, store.DemoteDefaultShippingProfileParams{StoreID: in.StoreID, ProfileID: existing.ProfileID, Now: now}); err != nil {
				return err
			}
		}
		if _, err := q.UpdateShippingProfile(ctx, store.UpdateShippingProfileParams{
			StoreID: in.StoreID, ProfileID: existing.ProfileID, ExpectedVersion: in.ExpectedVersion, Name: in.Name, IsDefault: in.IsDefault, HandlingDays: in.HandlingDays, Now: now,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict()
			}
			return mapWriteError(ctx, err)
		}
		if err := q.DeleteShippingZones(ctx, existing.ProfileID); err != nil {
			return err
		}
		return writeZones(ctx, q, existing.ProfileID, in.Zones)
	})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	return s.Get(ctx, in.StoreID, in.ProfileID)
}

func (s *Service) beginWrite(ctx context.Context, q *store.Queries, in model.ShippingProfileInput) (time.Time, error) {
	locked, err := stint.Lock(ctx, q, in.StoreID)
	if err != nil {
		return time.Time{}, err
	}
	now := s.d.Now().UTC()
	current, err := stint.Load(ctx, q, locked, now)
	if err != nil {
		return time.Time{}, err
	}
	if err := model.Authorize(uitext.LocaleFrom(ctx), current, model.CapStorefrontWrite); err != nil {
		return time.Time{}, err
	}
	if err := Validate(ctx, locked.Currency, in); err != nil {
		return time.Time{}, err
	}
	if err := checkOptionsInStore(ctx, q, in); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func (s *Service) Delete(ctx context.Context, storeID, profileID, expectedVersion int64) error {
	if err := model.Positive(storeID, profileID); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := stint.Lock(ctx, q, storeID)
		if err != nil {
			return err
		}
		current, err := stint.Load(ctx, q, locked, s.d.Now().UTC())
		if err != nil {
			return err
		}
		if err := model.Authorize(uitext.LocaleFrom(ctx), current, model.CapStorefrontWrite); err != nil {
			return err
		}
		existing, err := q.ShippingProfileForUpdate(ctx, store.ShippingProfileForUpdateParams{StoreID: storeID, ProfileID: profileID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound(ctx)
		}
		if err != nil {
			return err
		}
		if existing.Version != expectedVersion {
			return errVersionConflict()
		}
		if existing.IsDefault {
			return apperr.ForUser(apperr.KindFailedPrecondition, sellertext.ShippingFeeDefaultRequired(uitext.LocaleFrom(ctx)))
		}
		if err := q.DeleteShippingZones(ctx, profileID); err != nil {
			return err
		}
		if err := q.DeleteShippingProfile(ctx, store.DeleteShippingProfileParams{StoreID: storeID, ProfileID: profileID}); err != nil {
			return err
		}
		return events.PublishRequired(ctx, s.d.Events, model.ShippingProfileDeleted{StoreID: storeID, ProfileID: profileID}, model.ShippingProfileCatalogSubscriber)
	})
}

func writeZones(ctx context.Context, q *store.Queries, profileID int64, zones []shipzone.Zone) error {
	for i, z := range zones {
		zoneID, err := q.InsertShippingZone(ctx, store.InsertShippingZoneParams{
			ProfileID: profileID, Position: int32(i + 1), Name: z.Name, IsRestOfWorld: z.IsRestOfWorld,
		})
		if err != nil {
			return err
		}
		for _, m := range z.Members {
			if err := q.InsertShippingZoneMember(ctx, store.InsertShippingZoneMemberParams{
				ZoneID: zoneID, RegionCode: m.RegionCode, AdministrativeArea: m.AdministrativeArea, Locality: m.Locality,
			}); err != nil {
				return err
			}
		}
		for _, r := range z.Rates {
			if err := q.InsertShippingRate(ctx, store.InsertShippingRateParams{
				ZoneID: zoneID, OptionID: r.OptionID, Kind: string(r.Kind), Amount: r.Amount, AdditionalItemAmount: r.AdditionalItemAmount,
				FreeShippingThreshold: r.FreeShippingThreshold, Currency: r.Currency,
				TransitDaysMin: r.TransitDaysMin, TransitDaysMax: r.TransitDaysMax,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func sameContent(p model.ShippingProfile, in model.ShippingProfileInput) bool {
	if p.Name != in.Name || p.IsDefault != in.IsDefault || p.HandlingDays != in.HandlingDays || len(p.Zones) != len(in.Zones) {
		return false
	}
	for i := range p.Zones {
		if !sameZone(p.Zones[i], in.Zones[i]) {
			return false
		}
	}
	return true
}

func sameZone(a, b shipzone.Zone) bool {
	if a.Name != b.Name || a.IsRestOfWorld != b.IsRestOfWorld || !sameRates(a.Rates, b.Rates) {
		return false
	}
	am, bm := slices.Clone(a.Members), slices.Clone(b.Members)
	cmp := func(x, y shipzone.Member) int {
		if c := compareStr(x.RegionCode, y.RegionCode); c != 0 {
			return c
		}
		if c := compareStr(x.AdministrativeArea, y.AdministrativeArea); c != 0 {
			return c
		}
		return compareStr(x.Locality, y.Locality)
	}
	slices.SortFunc(am, cmp)
	slices.SortFunc(bm, cmp)
	return slices.Equal(am, bm)
}

func compareStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func errNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, sellertext.ShippingFeeProfileNotFound(uitext.LocaleFrom(ctx)))
}

func errVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "shipping profile was changed")
}

func mapWriteError(ctx context.Context, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == nameKey {
		return apperr.ForUser(apperr.KindAlreadyExists, sellertext.ShippingFeeProfileNameTaken(uitext.LocaleFrom(ctx)))
	}
	return err
}

func sameRates(a, b []shipzone.Rate) bool {
	if len(a) != len(b) {
		return false
	}
	byOption := func(x, y shipzone.Rate) int { return int(x.OptionID - y.OptionID) }
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, byOption)
	slices.SortFunc(b, byOption)
	for i := range a {
		ra, rb := a[i], b[i]
		if ra.OptionID != rb.OptionID || ra.Kind != rb.Kind || ra.Currency != rb.Currency || ra.Amount != rb.Amount ||
			ra.AdditionalItemAmount != rb.AdditionalItemAmount || ra.TransitDaysMin != rb.TransitDaysMin || ra.TransitDaysMax != rb.TransitDaysMax {
			return false
		}
		if (ra.FreeShippingThreshold == nil) != (rb.FreeShippingThreshold == nil) ||
			(ra.FreeShippingThreshold != nil && *ra.FreeShippingThreshold != *rb.FreeShippingThreshold) {
			return false
		}
	}
	return true
}

func checkOptionsInStore(ctx context.Context, q *store.Queries, in model.ShippingProfileInput) error {
	var ids []int64
	for _, z := range in.Zones {
		for _, r := range z.Rates {
			ids = append(ids, r.OptionID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := q.ShippingOptionIDsInStore(ctx, store.ShippingOptionIDsInStoreParams{StoreID: in.StoreID, OptionIds: ids})
	if err != nil {
		return err
	}
	known := make(map[int64]bool, len(found))
	for _, id := range found {
		known[id] = true
	}
	c := &collector{}
	l := uitext.LocaleFrom(ctx)
	for i, z := range in.Zones {
		for j, r := range z.Rates {
			if !known[r.OptionID] {
				c.add(fmt.Sprintf("Zones[%d].Rates[%d].OptionID", i, j), sellertext.ShippingFeeOptionUnknown(l))
			}
		}
	}
	return c.err()
}
