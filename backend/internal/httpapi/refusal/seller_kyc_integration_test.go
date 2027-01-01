//go:build integration

package refusal_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type applicant struct {
	actor
	etag    string
	assets  []string
	content []string
}

func (w *world) applicant(t *testing.T, documents int) applicant {
	t.Helper()
	ctx := context.Background()
	a := applicant{actor: w.customer(t)}
	if _, err := w.stack.Identity.SetSelfEnteredEmail(ctx, a.account, "kyc-"+nonce()+"@example.com"); err != nil {
		t.Fatal(err)
	}
	store, err := w.stack.Seller.Apply(ctx, seller.ApplyInput{
		AccountID: a.account, StoreName: "店" + nonce(), ContactPhone: "0912345678",
		Address:            &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", Lines: []string{"測試路一號"}},
		AcceptedAgreements: seller.CurrentApplyAcceptances(),
	})
	store = must(t, store, err)
	a.store = store.StoreID
	refs := []seller.KYCDocumentRef{}
	for range documents {
		refs = append(refs, seller.KYCDocumentRef{StagedToken: w.companyDocument(t, &a)})
	}
	draft := sellerfixture.CompanyDraft(a.account, sellerfixture.TaxIDTwo)
	draft.CompanyDocuments = &refs
	saved, err := w.stack.Seller.SaveKYCDraft(ctx, draft)
	saved = must(t, saved, err)
	a.etag = rpc.Etag(saved.Version)
	for i := range documents {
		a.assets = append(a.assets, w.text(t, "SELECT asset_id::text FROM seller.kyc_documents WHERE application_id = $1 AND position = $2", saved.ID.String(), i))
	}
	return a
}

func (w *world) companyDocument(t *testing.T, a *applicant) string {
	t.Helper()
	content := "證件" + nonce()
	a.content = append(a.content, content)
	return w.uploads.Secure(t, media.Uploader{AccountID: a.account}, "kyc-"+nonce(), []byte("%PDF-1.4 "+content)).Token
}

func (w *world) applicationOf(a applicant) func(*testing.T) string {
	return w.snapshot(
		from("seller.kyc_applications WHERE store_id = $1", a.store),
		from("seller.kyc_documents WHERE application_id IN (SELECT application_id FROM seller.kyc_applications WHERE store_id = $1)", a.store),
		from("media.staged_uploads WHERE uploader_account_id = $1", a.account),
	)
}

func (w *world) saveDocument(a applicant, document *pb.KYCDocument) (proto.Message, error) {
	return reply(w.sellerApp().SaveKYCDraft(context.Background(), as(a.actor, &pb.SaveKYCDraftRequest{
		Application: &pb.KYCApplication{Etag: a.etag, Subject: &pb.KYCApplication_Business{Business: &pb.BusinessKYC{CompanyDocuments: []*pb.KYCDocument{document}}}},
		UpdateMask:  &fieldmaskpb.FieldMask{Paths: []string{"business.company_documents"}},
	})))
}

func kycAssetCase(t *testing.T, w *world) probe {
	a, b := w.applicant(t, 1), w.applicant(t, 1)
	save := func(who applicant, asset string) (proto.Message, error) {
		return w.saveDocument(who, &pb.KYCDocument{AssetId: asset})
	}
	return probe{
		target: a.assets[0], absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return save(b, sent) },
		owner: func(t *testing.T) {
			_, err := save(a, a.assets[0])
			ownerOK(t, err)
		},
		snapshot: w.applicationOf(a),
		secrets:  []string{w.storeCode(t, a.actor)},
	}
}

func kycTokenCase(t *testing.T, w *world) probe {
	a, b := w.applicant(t, 1), w.applicant(t, 1)
	offered := w.companyDocument(t, &a)
	save := func(who applicant, token string) (proto.Message, error) {
		return w.saveDocument(who, &pb.KYCDocument{StagedToken: token})
	}
	return probe{
		target: offered, absent: unknownToken(offered),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return save(b, sent) },
		owner: func(t *testing.T) {
			_, err := save(a, offered)
			ownerOK(t, err)
		},
		snapshot: w.applicationOf(a),
		secrets:  []string{w.storeCode(t, a.actor)},
	}
}

func (w *world) fileRequest(who actor, method, path, body string) (proto.Message, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, w.base+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+who.token)
	res, err := w.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 300 {
		return wrapperspb.Bytes(got), nil
	}
	code := connect.CodeUnknown
	switch res.StatusCode {
	case http.StatusNotFound:
		code = connect.CodeNotFound
	case http.StatusForbidden:
		code = connect.CodePermissionDenied
	case http.StatusConflict:
		code = connect.CodeAborted
	}
	return nil, connect.NewError(code, errors.New(strconv.Itoa(res.StatusCode)+" "+string(got)))
}

func kycFileCase(t *testing.T, w *world) probe {
	a, b := w.applicant(t, 2), w.applicant(t, 1)
	read := func(who applicant, position string) (proto.Message, error) {
		return w.fileRequest(who.actor, http.MethodGet, "/api/files/seller/kyc/"+position, "")
	}
	return probe{
		target: "1", absent: "7",
		as: func(_ *testing.T, sent string) (proto.Message, error) { return read(b, sent) },
		owner: func(t *testing.T) {
			_, err := read(a, "1")
			ownerOK(t, err)
		},
		snapshot: w.applicationOf(a),
		secrets:  []string{a.content[1]},
	}
}

func sellerKYCCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(sellerApp, "SaveKYCDraft", "application.business.company_documents.asset_id"):     kycAssetCase,
		key(sellerApp, "SaveKYCDraft", "application.business.company_documents.staged_token"): kycTokenCase,
		"GET /api/files/seller/kyc/{document} document":                                       kycFileCase,
	}
}
