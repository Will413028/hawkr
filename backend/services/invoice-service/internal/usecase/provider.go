package usecase

import (
	"context"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
)

type ProviderClient interface {
	IssueInvoice(ctx context.Context, cred amego.Credential, req amego.IssueRequest) (*amego.IssueResult, error)

	VoidInvoice(ctx context.Context, cred amego.Credential, req amego.VoidRequest) (*amego.VoidAccepted, error)

	IssueAllowance(ctx context.Context, cred amego.Credential, req amego.AllowanceRequest) (*amego.AllowanceResult, error)

	QueryAllowance(ctx context.Context, cred amego.Credential, allowanceNumber string) (*amego.AllowanceDetail, error)

	QueryInvoiceByNumber(ctx context.Context, cred amego.Credential, number string) (*amego.InvoiceDetail, error)

	QueryCompanyNames(ctx context.Context, cred amego.Credential, bans []string) (map[string]string, error)
	ListTracks(ctx context.Context, cred amego.Credential, year, period int) ([]amego.Track, error)

	VerifyMobileBarcode(ctx context.Context, cred amego.Credential, barcode string) error
}
