package shipprofile

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/store"
	shippingtext "github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/zone"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Stores Stores
	Now    func() time.Time
	NewID  func() uuid.UUID
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.DB == nil || d.Events == nil || d.Stores == nil || d.Now == nil || d.NewID == nil {
		panic("shipprofile: missing dependency")
	}
	return &Service{d: d}
}

const nameKey = "shipping_profiles_store_name_key"

func (s *Service) List(ctx context.Context, storeID ids.StoreID) ([]model.ShippingProfile, error) {
	if err := model.Positive(storeID); err != nil {
		return nil, err
	}
	profiles, _, err := load(ctx, store.New(s.d.DB.Conn(ctx)), store.ShippingSettingsParams{StoreID: storeID, EveryProfile: true, ProfileIds: []uuid.UUID{}})
	return profiles, err
}

func (s *Service) Get(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID) (model.ShippingProfile, error) {
	if err := errors.Join(model.Positive(storeID), model.Present(profileID.UUID())); err != nil {
		return model.ShippingProfile{}, err
	}
	return loadProfile(ctx, store.New(s.d.DB.Conn(ctx)), storeID, profileID)
}

func loadProfile(ctx context.Context, q *store.Queries, storeID ids.StoreID, profileID ids.ShippingProfileID) (model.ShippingProfile, error) {
	profiles, _, err := load(ctx, q, store.ShippingSettingsParams{StoreID: storeID, ProfileIds: []uuid.UUID{profileID.UUID()}})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	i := slices.IndexFunc(profiles, func(p model.ShippingProfile) bool { return p.ID == profileID })
	if i < 0 {
		return model.ShippingProfile{}, errNotFound(ctx)
	}
	return profiles[i], nil
}

func (s *Service) Configured(ctx context.Context, storeID ids.StoreID) (bool, error) {
	if err := model.Positive(storeID); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ShippingProfileConfigured(ctx, storeID)
}

func (s *Service) InStore(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID) (bool, error) {
	if err := errors.Join(model.Positive(storeID), model.Present(profileID.UUID())); err != nil {
		return false, err
	}
	return store.New(s.d.DB.Conn(ctx)).ShippingProfileInStore(ctx, store.ShippingProfileInStoreParams{StoreID: storeID, ProfileID: profileID})
}

type storedSettings struct {
	Profiles []storedProfile `json:"profiles"`
	Options  []storedOption  `json:"options"`
}

type storedProfile struct {
	ID           ids.ShippingProfileID `json:"id"`
	Position     int32                 `json:"position"`
	Name         string                `json:"name"`
	IsDefault    bool                  `json:"isDefault"`
	HandlingDays int32                 `json:"handlingDays"`
	Version      int64                 `json:"version"`
	CreatedAt    time.Time             `json:"createdAt"`
	UpdatedAt    time.Time             `json:"updatedAt"`
	Zones        []storedZone          `json:"zones"`
}

type storedZone struct {
	ID            uuid.UUID      `json:"id"`
	Name          string         `json:"name"`
	IsRestOfWorld bool           `json:"isRestOfWorld"`
	Members       []storedMember `json:"members"`
	Rates         []storedRate   `json:"rates"`
}

type storedMember struct {
	RegionCode         string `json:"regionCode"`
	AdministrativeArea string `json:"administrativeArea"`
	Locality           string `json:"locality"`
}

type storedRate struct {
	OptionID              ids.ShippingOptionID `json:"optionId"`
	Kind                  zone.RateKind        `json:"kind"`
	Amount                int64                `json:"amount"`
	AdditionalItemAmount  int64                `json:"additionalItemAmount"`
	FreeShippingThreshold *int64               `json:"freeShippingThreshold"`
	Currency              string               `json:"currency"`
	TransitDaysMin        int32                `json:"transitDaysMin"`
	TransitDaysMax        int32                `json:"transitDaysMax"`
}

type storedOption struct {
	ID   ids.ShippingOptionID `json:"id"`
	Name string               `json:"name"`
}

func (s *Service) Quote(ctx context.Context, storeID ids.StoreID, lines []model.QuoteLine, dest postaladdr.Address) (model.ShippingQuote, error) {
	if err := model.Positive(storeID); err != nil {
		return model.ShippingQuote{}, err
	}
	l := uitext.LocaleFrom(ctx)
	if len(lines) == 0 {
		return model.ShippingQuote{}, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeQuantityInvalid(l)).On("lines")
	}
	referenced := []ids.ShippingProfileID{}
	for _, line := range lines {
		if line.ShippingProfileID != nil {
			referenced = append(referenced, *line.ShippingProfileID)
		}
	}
	profiles, options, err := load(ctx, store.New(s.d.DB.Conn(ctx)), store.ShippingSettingsParams{StoreID: storeID, ProfileIds: ids.UUIDs(referenced)})
	if err != nil {
		return model.ShippingQuote{}, err
	}
	var defaultID ids.ShippingProfileID
	if i := slices.IndexFunc(profiles, func(p model.ShippingProfile) bool { return p.IsDefault }); i >= 0 {
		defaultID = profiles[i].ID
	}
	if defaultID.IsZero() {
		return model.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the store has no default shipping profile").WithReason(apperr.ReasonShippingFeeNotConfigured)
	}
	known := make(map[ids.ShippingProfileID]bool, len(profiles))
	for _, p := range profiles {
		known[p.ID] = true
	}
	groups, err := groupLines(l, defaultID, known, lines)
	if err != nil {
		return model.ShippingQuote{}, err
	}
	used := slices.DeleteFunc(profiles, func(p model.ShippingProfile) bool { return groups[p.ID] == nil })
	return priceProfiles(l, used, groups, dest, options)
}

func load(ctx context.Context, q *store.Queries, params store.ShippingSettingsParams) ([]model.ShippingProfile, []storedOption, error) {
	raw, err := q.ShippingSettings(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	var settings storedSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, nil, fmt.Errorf("shipping：解讀運送設定：%w", err)
	}
	out := make([]model.ShippingProfile, len(settings.Profiles))
	for i, p := range settings.Profiles {
		zones := make([]zone.Zone, len(p.Zones))
		for j, z := range p.Zones {
			zones[j] = zone.Zone{ID: z.ID, Name: z.Name, IsRestOfWorld: z.IsRestOfWorld}
			for _, m := range z.Members {
				zones[j].Members = append(zones[j].Members, zone.Member{RegionCode: m.RegionCode, AdministrativeArea: m.AdministrativeArea, Locality: m.Locality})
			}
			for _, r := range z.Rates {
				zones[j].Rates = append(zones[j].Rates, zone.Rate{
					OptionID: r.OptionID, Kind: r.Kind, Currency: r.Currency, Amount: r.Amount,
					AdditionalItemAmount: r.AdditionalItemAmount, FreeShippingThreshold: r.FreeShippingThreshold,
					TransitDaysMin: r.TransitDaysMin, TransitDaysMax: r.TransitDaysMax,
				})
			}
		}
		out[i] = model.ShippingProfile{
			Profile: zone.Profile{
				ID: p.ID, StoreID: params.StoreID, Name: p.Name, IsDefault: p.IsDefault, HandlingDays: p.HandlingDays, Version: p.Version, Zones: zones,
			},
			Position: p.Position, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		}
	}
	return out, settings.Options, nil
}

type group struct {
	quantity int32
	subtotal int64
}

func groupLines(l uitext.Locale, defaultID ids.ShippingProfileID, known map[ids.ShippingProfileID]bool, lines []model.QuoteLine) (map[ids.ShippingProfileID]*group, error) {
	groups := map[ids.ShippingProfileID]*group{}
	for _, line := range lines {
		id := defaultID
		if line.ShippingProfileID != nil && known[*line.ShippingProfileID] {
			id = *line.ShippingProfileID
		}
		if line.Quantity < 1 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeQuantityInvalid(l)).On("quantity")
		}
		if line.Subtotal < 0 {
			return nil, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeSubtotalNegative(l)).On("subtotal")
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

func priceProfiles(l uitext.Locale, profiles []model.ShippingProfile, groups map[ids.ShippingProfileID]*group, dest postaladdr.Address, options []storedOption) (model.ShippingQuote, error) {
	slices.SortFunc(profiles, func(a, b model.ShippingProfile) int { return cmp.Compare(a.Position, b.Position) })
	names := make(map[ids.ShippingOptionID]string, len(options))
	for _, o := range options {
		names[o.ID] = o.Name
	}
	out := model.ShippingQuote{}
	offers := make([]map[ids.ShippingOptionID]model.ProfileQuote, len(profiles))
	for i, p := range profiles {
		matched, err := zone.Resolve(p.Profile, dest)
		if err != nil {
			return model.ShippingQuote{}, err
		}
		if len(matched.Rates) == 0 {
			return model.ShippingQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "destination is not served by the shipping profile").WithReason(apperr.ReasonDestinationNotServed)
		}
		g := groups[p.ID]
		offers[i] = make(map[ids.ShippingOptionID]model.ProfileQuote, len(matched.Rates))
		for _, r := range matched.Rates {
			rq, err := model.QuoteRate(l, r, g.quantity, g.subtotal)
			if err != nil {
				return model.ShippingQuote{}, err
			}
			if out.Currency == "" {
				out.Currency = r.Currency
			}
			offers[i][r.OptionID] = model.ProfileQuote{
				ProfileID: p.ID, ProfileVersion: p.Version, ZoneName: matched.Name, IsRestOfWorld: matched.IsRestOfWorld,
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
			if _, ok := offer[o.ID]; !ok {
				everywhere = false
				break
			}
		}
		if !everywhere {
			continue
		}
		oq := model.OptionQuote{Handle: o.ID.String(), OptionID: o.ID, Name: o.Name}
		for _, offer := range offers {
			pq := offer[o.ID]
			oq.Fee += pq.Fee
			oq.Profiles = append(oq.Profiles, pq)
		}
		out.Options = append(out.Options, oq)
	}
	if len(out.Options) > 0 {
		return out, nil
	}
	combined := model.OptionQuote{Handle: model.CombinedOptionHandle, Combined: true, Name: shippingtext.ShippingFeeCombinedOptionName(l).String()}
	for _, offer := range offers {
		var cheapest *model.ProfileQuote
		for _, o := range options {
			pq, ok := offer[o.ID]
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
	var saved ids.ShippingProfileID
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
			return apperr.ForUser(apperr.KindFailedPrecondition, shippingtext.ShippingFeeProfileLimit(l))
		}
		if count == 0 && !in.IsDefault {
			return apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeDefaultRequired(l)).On("IsDefault")
		}
		if in.IsDefault {
			if _, err := q.DemoteDefaultShippingProfile(ctx, store.DemoteDefaultShippingProfileParams{StoreID: in.StoreID, ProfileID: ids.ShippingProfileID{}, Now: now}); err != nil {
				return err
			}
		}
		row, err := q.InsertShippingProfile(ctx, store.InsertShippingProfileParams{ProfileID: ids.New[ids.ShippingProfileID](s.d.NewID), StoreID: in.StoreID, Name: in.Name, IsDefault: in.IsDefault, HandlingDays: in.HandlingDays, Now: now})
		if err != nil {
			return mapWriteError(ctx, err)
		}
		saved = row.ProfileID
		return s.writeZones(ctx, q, row.ProfileID, in.Zones)
	})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	return s.Get(ctx, in.StoreID, saved)
}

func (s *Service) Update(ctx context.Context, in model.ShippingProfileInput) (model.ShippingProfile, error) {
	if err := errors.Join(model.Positive(in.StoreID), model.Present(in.ProfileID.UUID())); err != nil {
		return model.ShippingProfile{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.ShippingProfile{}, apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeVersionInvalid(uitext.LocaleFrom(ctx))).On("ExpectedVersion")
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now, err := s.beginWrite(ctx, q, in)
		if err != nil {
			return err
		}
		existing, err := loadProfile(ctx, q, in.StoreID, in.ProfileID)
		if err != nil {
			return err
		}
		if existing.Version != in.ExpectedVersion {
			return errVersionConflict()
		}
		if existing.IsDefault && !in.IsDefault {
			return apperr.ForUser(apperr.KindInvalidInput, shippingtext.ShippingFeeDefaultRequired(uitext.LocaleFrom(ctx))).On("IsDefault")
		}
		if sameContent(existing, in) {
			return nil
		}
		if in.IsDefault && !existing.IsDefault {
			if _, err := q.DemoteDefaultShippingProfile(ctx, store.DemoteDefaultShippingProfileParams{StoreID: in.StoreID, ProfileID: existing.ID, Now: now}); err != nil {
				return err
			}
		}
		if _, err := q.UpdateShippingProfile(ctx, store.UpdateShippingProfileParams{
			StoreID: in.StoreID, ProfileID: existing.ID, ExpectedVersion: in.ExpectedVersion, Name: in.Name, IsDefault: in.IsDefault, HandlingDays: in.HandlingDays, Now: now,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict()
			}
			return mapWriteError(ctx, err)
		}
		if err := q.DeleteShippingZones(ctx, existing.ID); err != nil {
			return err
		}
		return s.writeZones(ctx, q, existing.ID, in.Zones)
	})
	if err != nil {
		return model.ShippingProfile{}, err
	}
	return s.Get(ctx, in.StoreID, in.ProfileID)
}

func (s *Service) lockForWrite(ctx context.Context, q *store.Queries, storeID ids.StoreID) (seller.Store, error) {
	if err := q.LockStoreShipping(ctx, storeID.UUID()); err != nil {
		return seller.Store{}, err
	}
	current, err := s.d.Stores.Store(ctx, storeID)
	if err != nil {
		return seller.Store{}, err
	}
	return current, seller.Authorize(uitext.LocaleFrom(ctx), current, seller.CapStorefrontWrite)
}

func (s *Service) beginWrite(ctx context.Context, q *store.Queries, in model.ShippingProfileInput) (time.Time, error) {
	current, err := s.lockForWrite(ctx, q, in.StoreID)
	if err != nil {
		return time.Time{}, err
	}
	now := s.d.Now().UTC()
	if err := Validate(ctx, current.Currency, in); err != nil {
		return time.Time{}, err
	}
	if err := checkOptionsInStore(ctx, q, in); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func (s *Service) Delete(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID, expectedVersion int64) error {
	if err := errors.Join(model.Positive(storeID), model.Present(profileID.UUID())); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := s.lockForWrite(ctx, q, storeID); err != nil {
			return err
		}
		existing, err := loadProfile(ctx, q, storeID, profileID)
		if err != nil {
			return err
		}
		if existing.Version != expectedVersion {
			return errVersionConflict()
		}
		if existing.IsDefault {
			return apperr.ForUser(apperr.KindFailedPrecondition, shippingtext.ShippingFeeDefaultRequired(uitext.LocaleFrom(ctx)))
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

func (s *Service) writeZones(ctx context.Context, q *store.Queries, profileID ids.ShippingProfileID, zones []zone.Zone) error {
	for i, z := range zones {
		zoneID := ids.New[ids.ShippingZoneID](s.d.NewID)
		if err := q.InsertShippingZone(ctx, store.InsertShippingZoneParams{
			ZoneID: zoneID, ProfileID: profileID, Position: int32(i + 1), Name: z.Name, IsRestOfWorld: z.IsRestOfWorld,
		}); err != nil {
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

func sameZone(a, b zone.Zone) bool {
	if a.Name != b.Name || a.IsRestOfWorld != b.IsRestOfWorld || !sameRates(a.Rates, b.Rates) {
		return false
	}
	am, bm := slices.Clone(a.Members), slices.Clone(b.Members)
	cmp := func(x, y zone.Member) int {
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
	return apperr.ForUser(apperr.KindNotFound, shippingtext.ShippingFeeProfileNotFound(uitext.LocaleFrom(ctx)))
}

func errVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "shipping profile was changed")
}

func mapWriteError(ctx context.Context, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == nameKey {
		return apperr.ForUser(apperr.KindAlreadyExists, shippingtext.ShippingFeeProfileNameTaken(uitext.LocaleFrom(ctx)))
	}
	return err
}

func sameRates(a, b []zone.Rate) bool {
	if len(a) != len(b) {
		return false
	}
	byOption := func(x, y zone.Rate) int { return x.OptionID.Compare(y.OptionID) }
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
	var optionIDs []ids.ShippingOptionID
	for _, z := range in.Zones {
		for _, r := range z.Rates {
			optionIDs = append(optionIDs, r.OptionID)
		}
	}
	if len(optionIDs) == 0 {
		return nil
	}
	found, err := q.ShippingOptionIDsInStore(ctx, store.ShippingOptionIDsInStoreParams{StoreID: in.StoreID, OptionIds: ids.UUIDs(optionIDs)})
	if err != nil {
		return err
	}
	known := make(map[ids.ShippingOptionID]bool, len(found))
	for _, id := range found {
		known[id] = true
	}
	c := &collector{}
	l := uitext.LocaleFrom(ctx)
	for i, z := range in.Zones {
		for j, r := range z.Rates {
			if !known[r.OptionID] {
				c.add(fmt.Sprintf("Zones[%d].Rates[%d].OptionID", i, j), shippingtext.ShippingFeeOptionUnknown(l))
			}
		}
	}
	return c.err()
}
