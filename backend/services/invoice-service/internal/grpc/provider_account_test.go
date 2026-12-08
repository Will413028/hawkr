package grpc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	pxStoreA    int64 = 2685914682
	pxStoreB    int64 = 2632049831
	pxAppKey          = "amego-app-key-SECRET-9f2c"
	pxTaxID           = "12345678"
	pxAccountID int64 = 3001
)

var pxNow = time.Date(2026, 8, 30, 8, 0, 0, 0, time.UTC)

type pxIssuers struct{ domain.IssuerRepository }

func (pxIssuers) GetByRef(_ context.Context, issuerType string, ref int64) (domain.Issuer, error) {
	if issuerType != codemeta.InvoiceIssuerTypeSeller.Value || ref != pxStoreA {
		return domain.Issuer{}, pkgerrors.NewBusiness(bizcode.InvoiceProviderAccountNotFound,
			bizcode.Message(bizcode.InvoiceProviderAccountNotFound))
	}
	return domain.Issuer{ID: 900, IssuerType: issuerType, IssuerRefID: ref}, nil
}

type pxProfiles struct {
	domain.SellerTaxProfileRepository
}

func (pxProfiles) GetByIssuer(context.Context, int64) (domain.SellerTaxProfile, error) {
	taxID := pxTaxID
	return domain.SellerTaxProfile{
		ID: 500, IssuerID: 900, TaxID: &taxID,
		ReviewStatus: codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value,
	}, nil
}

type pxAccounts struct {
	domain.ProviderAccountRepository
	row      domain.ProviderAccount
	exists   bool
	seenKeys []string
}

func (r *pxAccounts) GetByIssuer(context.Context, int64, string) (domain.ProviderAccount, error) {
	if !r.exists {
		return domain.ProviderAccount{}, pkgerrors.NewBusiness(bizcode.InvoiceProviderAccountNotFound,
			bizcode.Message(bizcode.InvoiceProviderAccountNotFound))
	}
	return r.row, nil
}

func (r *pxAccounts) Create(_ context.Context, in domain.NewProviderAccount) error {
	r.seenKeys = append(r.seenKeys, in.AppKey)
	r.row = domain.ProviderAccount{
		ID: in.ID, IssuerID: in.IssuerID, Provider: in.Provider, ProviderTaxID: in.ProviderTaxID,
		Status: in.Status, CredentialLast4: "9f2c",
	}
	r.exists = true
	return nil
}

func (r *pxAccounts) ResubmitCredential(_ context.Context, in domain.ResubmitProviderCredential) (bool, bool, error) {
	r.seenKeys = append(r.seenKeys, in.AppKey)
	r.row.Status = codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value
	r.row.Version++
	return true, false, nil
}

func (r *pxAccounts) StartVerification(context.Context, int64, int64, time.Time) (bool, error) {
	r.row.Status = codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value
	r.row.Version++
	return true, nil
}

func (r *pxAccounts) LandVerification(_ context.Context, in domain.LandProviderVerification) (bool, error) {
	r.row.Status = in.NextStatus
	r.row.StatusReason = &in.StatusReason
	r.row.Version++
	return true, nil
}

func (r *pxAccounts) SetAutomationCutover(_ context.Context, _, _ int64, cutoverAt, _ time.Time) (bool, error) {
	r.row.AutomationCutoverAt = &cutoverAt
	r.row.Version++
	return true, nil
}

func (r *pxAccounts) WithDecryptedCredential(_ context.Context, _ int64, fn func(string, string) error) error {
	return fn(pxTaxID, pxAppKey)
}

type pxOps struct{ domain.OperationRepository }

func (pxOps) CountOpenForIssuer(context.Context, int64) (int64, error) { return 0, nil }

type pxCutovers struct {
	domain.ProviderCutoverRepository
}

func (pxCutovers) CloseOpen(context.Context, int64, time.Time) (int64, error) { return 0, nil }
func (pxCutovers) Create(_ context.Context, in domain.NewProviderCutover) (domain.ProviderCutover, error) {
	return domain.ProviderCutover{ProviderAccountID: in.ProviderAccountID}, nil
}

type pxAudit struct{ domain.AuditRepository }

func (pxAudit) AppendStatusHistory(context.Context, domain.NewStatusHistoryEntry) error { return nil }
func (pxAudit) AppendAdminAuditLog(context.Context, domain.NewAdminAuditLogEntry) (int64, error) {
	return 55, nil
}

type pxProvider struct{}

func (pxProvider) IssueInvoice(context.Context, amego.Credential, amego.IssueRequest) (*amego.IssueResult, error) {
	return nil, nil
}
func (pxProvider) VerifyMobileBarcode(context.Context, amego.Credential, string) error { return nil }
func (pxProvider) QueryCompanyNames(context.Context, amego.Credential, []string) (map[string]string, error) {
	return map[string]string{pxTaxID: "測試股份有限公司"}, nil
}
func (pxProvider) ListTracks(context.Context, amego.Credential, int, int) ([]amego.Track, error) {
	return []amego.Track{{Code: "AB", TrackAPICode: "api-1"}}, nil
}

func newProviderServer(exists bool, status string) (*InvoiceServer, *pxAccounts) {
	accounts := &pxAccounts{exists: exists}
	if exists {
		verified := pxNow.Add(-time.Hour)
		accounts.row = domain.ProviderAccount{
			ID: pxAccountID, IssuerID: 900, Provider: "AMEGO", ProviderTaxID: pxTaxID,
			Status: status, Version: 0, CredentialLast4: "9f2c", VerifiedAt: &verified,
		}
	}
	uc := usecase.NewProviderAccount(xTx{}, pxIssuers{}, pxProfiles{}, accounts,
		pxOps{}, nil, pxAudit{}, pxCutovers{}, pxProvider{}, func() int64 { return 4242 }, zap.NewNop()).
		WithClock(func() time.Time { return pxNow })
	return NewInvoiceServer(nil, nil, nil, nil, nil, nil, nil, nil, uc, nil, nil, nil, nil, nil, nil, nil, nil, nil), accounts
}

func TestProviderWritesForeignAndMissingAreByteIdentical(t *testing.T) {
	cases := []struct {
		name string
		call func(*InvoiceServer, int64) (*pb.SellerProviderAccountResponse, error)
	}{
		{"25 verify", func(s *InvoiceServer, store int64) (*pb.SellerProviderAccountResponse, error) {
			return s.VerifySellerProviderAccount(context.Background(), &pb.VerifySellerProviderAccountRequest{
				StoreId: store, ExpectedVersion: "0",
			})
		}},
		{"26 activate", func(s *InvoiceServer, store int64) (*pb.SellerProviderAccountResponse, error) {
			return s.ActivateSellerProviderAccount(context.Background(), &pb.ActivateSellerProviderAccountRequest{
				StoreId: store, CutoverAt: pxNow.Add(time.Hour).Format(time.RFC3339), ExpectedVersion: "0",
			})
		}},
		{"27 rotate", func(s *InvoiceServer, store int64) (*pb.SellerProviderAccountResponse, error) {
			return s.RotateSellerProviderCredentials(context.Background(), &pb.RotateSellerProviderCredentialsRequest{
				StoreId: store, AppKey: "another-key", ExpectedVersion: "0",
			})
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			foreignSrv, _ := newProviderServer(false, "")
			foreign, err := tc.call(foreignSrv, pxStoreB)
			if err != nil {
				t.Fatalf("越權應回 envelope 不是 gRPC error：%v", err)
			}
			missingSrv, _ := newProviderServer(false, "")
			missing, err := tc.call(missingSrv, pxStoreA)
			if err != nil {
				t.Fatalf("查無應回 envelope 不是 gRPC error：%v", err)
			}
			if foreign.GetCode() != bizcode.InvoiceProviderAccountNotFound {
				t.Fatalf("code = %d, want 9330", foreign.GetCode())
			}
			a, _ := proto.Marshal(foreign)
			b, _ := proto.Marshal(missing)
			if string(a) != string(b) {
				t.Fatalf("越權與查無的回應不同：\n越權 %+v\n查無 %+v", foreign, missing)
			}
		})
	}
}

func TestAdminProviderWritesForeignAndMissingAreByteIdentical(t *testing.T) {
	srvA, _ := newProviderServer(false, "")
	srvB, _ := newProviderServer(false, "")

	unknown, err := srvA.HealthCheckProviderAccountForAdmin(context.Background(),
		&pb.HealthCheckProviderAccountForAdminRequest{ActorAccountId: 42, StoreId: "999"})
	if err != nil {
		t.Fatalf("應回 envelope：%v", err)
	}
	noAccount, err := srvB.HealthCheckProviderAccountForAdmin(context.Background(),
		&pb.HealthCheckProviderAccountForAdminRequest{ActorAccountId: 42, StoreId: "2685914682"})
	if err != nil {
		t.Fatalf("應回 envelope：%v", err)
	}
	if unknown.GetCode() != bizcode.InvoiceProviderAccountNotFound {
		t.Fatalf("code = %d, want 9330", unknown.GetCode())
	}
	a, _ := proto.Marshal(unknown)
	b, _ := proto.Marshal(noAccount)
	if string(a) != string(b) {
		t.Fatalf("兩種查無的回應不同：\n%+v\n%+v", unknown, noAccount)
	}
}

func TestPutCredentialsResponseNeverCarriesAppKey(t *testing.T) {
	s, accounts := newProviderServer(false, "")

	resp, err := s.PutSellerProviderCredentials(context.Background(), &pb.PutSellerProviderCredentialsRequest{
		StoreId: pxStoreA, Provider: "AMEGO", SellerTaxId: pxTaxID, AppKey: pxAppKey,
		ConsentVersion: "v1", ExpectedVersion: "0", IdempotencyKey: "idem-24",
	})
	if err != nil {
		t.Fatalf("PutSellerProviderCredentials 失敗：%v", err)
	}
	if resp.GetCode() != 0 {
		t.Fatalf("應成功，實得 code=%d message=%q", resp.GetCode(), resp.GetMessage())
	}
	if len(accounts.seenKeys) != 1 || accounts.seenKeys[0] != pxAppKey {
		t.Fatalf("repository 應收到一次明文 AppKey，實得 %v", accounts.seenKeys)
	}
	raw, err := proto.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), pxAppKey) {
		t.Fatalf("回應的 wire bytes 洩漏 AppKey：%q", raw)
	}
	if resp.GetData().GetCredentialLast4() == "" {
		t.Fatalf("credential_last4 應回傳，供賣家自我確認")
	}
}

func TestVerifyResponseNeverCarriesAppKey(t *testing.T) {
	s, _ := newProviderServer(true, codemeta.InvoiceProviderAccountStatusCredentialSubmitted.Value)

	resp, err := s.VerifySellerProviderAccount(context.Background(), &pb.VerifySellerProviderAccountRequest{
		StoreId: pxStoreA, ExpectedVersion: "0", IdempotencyKey: "idem-25",
	})
	if err != nil {
		t.Fatalf("VerifySellerProviderAccount 失敗：%v", err)
	}
	if resp.GetCode() != 0 || resp.GetData().GetStatus() != codemeta.InvoiceProviderAccountStatusActive.Value {
		t.Fatalf("三項全過應回 ACTIVE，實得 code=%d status=%q", resp.GetCode(), resp.GetData().GetStatus())
	}
	raw, _ := proto.Marshal(resp)
	if strings.Contains(string(raw), pxAppKey) {
		t.Fatalf("驗證回應的 wire bytes 洩漏 AppKey")
	}
}

func TestProviderWritesRejectMalformedInput(t *testing.T) {
	s, _ := newProviderServer(true, codemeta.InvoiceProviderAccountStatusActive.Value)

	cases := []struct {
		name string
		call func() error
	}{
		{"缺 store_id", func() error {
			_, err := s.VerifySellerProviderAccount(context.Background(),
				&pb.VerifySellerProviderAccountRequest{ExpectedVersion: "0"})
			return err
		}},
		{"expected_version 非數字", func() error {
			_, err := s.VerifySellerProviderAccount(context.Background(),
				&pb.VerifySellerProviderAccountRequest{StoreId: pxStoreA, ExpectedVersion: "abc"})
			return err
		}},
		{"cutover_at 不是 ISO 8601", func() error {
			_, err := s.ActivateSellerProviderAccount(context.Background(),
				&pb.ActivateSellerProviderAccountRequest{
					StoreId: pxStoreA, CutoverAt: "2026-08-30", ExpectedVersion: "0"})
			return err
		}},
		{"統編少一碼", func() error {
			_, err := s.PutSellerProviderCredentials(context.Background(),
				&pb.PutSellerProviderCredentialsRequest{
					StoreId: pxStoreA, SellerTaxId: "1234567", AppKey: pxAppKey,
					ConsentVersion: "v1", ExpectedVersion: "0"})
			return err
		}},
		{"AppKey 空", func() error {
			_, err := s.PutSellerProviderCredentials(context.Background(),
				&pb.PutSellerProviderCredentialsRequest{
					StoreId: pxStoreA, SellerTaxId: pxTaxID, AppKey: "   ",
					ConsentVersion: "v1", ExpectedVersion: "0"})
			return err
		}},
		{"ADM 缺 confirmed", func() error {
			_, err := s.RevokeProviderAccountForAdmin(context.Background(),
				&pb.RevokeProviderAccountForAdminRequest{
					ActorAccountId: 42, StoreId: "2685914682", Reason: "x",
					Confirmed: false, ExpectedVersion: "0"})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("契約違規應回 InvalidArgument（400），實得 %v", err)
			}
		})
	}
}

func (pxProvider) VoidInvoice(context.Context, amego.Credential, amego.VoidRequest) (*amego.VoidAccepted, error) {
	return nil, errors.New("pxProvider: unexpected VoidInvoice")
}

func (pxProvider) IssueAllowance(context.Context, amego.Credential, amego.AllowanceRequest) (*amego.AllowanceResult, error) {
	return nil, errors.New("pxProvider: unexpected IssueAllowance")
}

func (pxProvider) QueryAllowance(context.Context, amego.Credential, string) (*amego.AllowanceDetail, error) {
	return nil, errors.New("pxProvider: unexpected QueryAllowance")
}

func (pxProvider) QueryInvoiceByNumber(context.Context, amego.Credential, string) (*amego.InvoiceDetail, error) {
	return nil, errors.New("pxProvider: unexpected QueryInvoiceByNumber")
}
