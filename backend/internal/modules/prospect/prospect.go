package prospect

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/lead"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Deps struct {
	DB     *db.DB
	Stores *seller.Module
	Media  *media.Module
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type ports struct {
	DB     *db.DB
	Stores lead.Stores
	Media  model.Media
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type Module struct {
	lead *lead.Service
}

func New(d Deps) *Module {
	required.Deps("prospect.New", map[string]bool{"DB": d.DB == nil, "Stores": d.Stores == nil, "Media": d.Media == nil, "NewID": d.NewID == nil, "Now": d.Now == nil})
	return newModule(ports{DB: d.DB, Stores: d.Stores, Media: d.Media, NewID: d.NewID, Now: d.Now})
}

func newModule(p ports) *Module {
	return &Module{lead: lead.New(lead.Deps{DB: p.DB, Stores: p.Stores, Media: p.Media, NewID: p.NewID, Now: p.Now})}
}

type ProspectStatus = model.ProspectStatus

type VendorType = model.VendorType

type OutreachStatus = model.OutreachStatus

type ContactKind = model.ContactKind

type ContactPoint = model.ContactPoint

type Prospect = model.Prospect

type ProspectFields = model.ProspectFields

type CreateProspectInput = model.CreateProspectInput

type UpdateProspectInput = model.UpdateProspectInput

type ProspectPreviewInput = model.ProspectPreviewInput

type ProspectMatchTier = model.ProspectMatchTier

type ProspectMatch = model.ProspectMatch

type ProspectCursor = model.ProspectCursor

type ProspectListInput = model.ProspectListInput

type ProspectPage = model.ProspectPage

type DuplicateCursor = model.DuplicateCursor

type DuplicatePair = model.DuplicatePair

type DuplicatePage = model.DuplicatePage

type TaxIDMatchCursor = model.TaxIDMatchCursor

type TaxIDMatch = model.TaxIDMatch

type TaxIDMatchPage = model.TaxIDMatchPage

type ArchiveProspectInput = model.ArchiveProspectInput

type RestoreProspectInput = model.RestoreProspectInput

type MarkProspectsDistinctInput = model.MarkProspectsDistinctInput

type MergeProspectsInput = model.MergeProspectsInput

type ConvertProspectInput = model.ConvertProspectInput

type ProspectImageUpload = model.ProspectImageUpload

const (
	ProspectStatusActive = model.ProspectStatusActive

	ProspectStatusArchived = model.ProspectStatusArchived

	ProspectStatusConverted = model.ProspectStatusConverted

	VendorIndividual = model.VendorIndividual

	VendorBusiness = model.VendorBusiness

	OutreachNotContacted = model.OutreachNotContacted

	OutreachInvited = model.OutreachInvited

	OutreachReplied = model.OutreachReplied

	OutreachDeclined = model.OutreachDeclined

	OutreachDoNotContact = model.OutreachDoNotContact

	OutreachConverted = model.OutreachConverted

	ContactEmail = model.ContactEmail

	ContactPhone = model.ContactPhone

	ContactWebsite = model.ContactWebsite

	ContactSocial = model.ContactSocial

	MatchTaxID = model.MatchTaxID

	MatchContact = model.MatchContact

	MatchName = model.MatchName

	ReasonTaxID = model.ReasonTaxID

	ReasonName = model.ReasonName

	ReasonEmail = model.ReasonEmail

	ReasonPhone = model.ReasonPhone

	ReasonDomain = model.ReasonDomain

	ReasonSocial = model.ReasonSocial
)

type MatchReason = model.MatchReason

func MatchReasonValues() []MatchReason { return model.MatchReasonValues() }

func ProspectStatusValues() []ProspectStatus { return model.ProspectStatusValues() }

func VendorTypeValues() []VendorType { return model.VendorTypeValues() }

func OutreachStatusValues() []OutreachStatus { return model.OutreachStatusValues() }

func ContactKindValues() []ContactKind { return model.ContactKindValues() }

func (m *Module) CreateProspect(ctx context.Context, in CreateProspectInput) (Prospect, error) {
	return m.lead.Create(ctx, in)
}

func (m *Module) PreviewProspect(ctx context.Context, in ProspectPreviewInput) ([]ProspectMatch, error) {
	return m.lead.Preview(ctx, in)
}

func (m *Module) Prospect(ctx context.Context, id ids.ProspectID) (Prospect, error) {
	return m.lead.Get(ctx, id)
}

func (m *Module) Prospects(ctx context.Context, in ProspectListInput) (ProspectPage, error) {
	return m.lead.List(ctx, in)
}

func (m *Module) UpdateProspect(ctx context.Context, in UpdateProspectInput) (Prospect, error) {
	return m.lead.Update(ctx, in)
}

func (m *Module) ArchiveProspect(ctx context.Context, in ArchiveProspectInput) (Prospect, error) {
	return m.lead.Archive(ctx, in)
}

func (m *Module) RestoreProspect(ctx context.Context, in RestoreProspectInput) (Prospect, error) {
	return m.lead.Restore(ctx, in)
}

func (m *Module) MarkProspectsDistinct(ctx context.Context, in MarkProspectsDistinctInput) error {
	return m.lead.MarkDistinct(ctx, in)
}

func (m *Module) MergeProspects(ctx context.Context, in MergeProspectsInput) (Prospect, error) {
	return m.lead.Merge(ctx, in)
}

func (m *Module) ConvertProspect(ctx context.Context, in ConvertProspectInput) (Prospect, error) {
	return m.lead.Convert(ctx, in)
}

func (m *Module) DuplicateProspects(ctx context.Context, pageSize int32, after *DuplicateCursor) (DuplicatePage, error) {
	return m.lead.Duplicates(ctx, pageSize, after)
}

func (m *Module) ProspectTaxIDMatches(ctx context.Context, pageSize int32, after *TaxIDMatchCursor) (TaxIDMatchPage, error) {
	return m.lead.TaxIDMatches(ctx, pageSize, after)
}
