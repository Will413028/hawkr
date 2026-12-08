package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/config"
	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type InvoiceServiceClient struct {
	conn   *grpc.ClientConn
	client pb.InvoiceServiceClient
}

var (
	invoiceDeadline               = envDurationMs("INVOICE_GRPC_DEADLINE_MS", 3000)
	invoiceCredentialTestDeadline = envDurationMs("INVOICE_GRPC_DEADLINE_CREDENTIAL_TEST_MS", 15000)
)

func envDurationMs(key string, defMs int) time.Duration {
	raw := config.GetEnvOrDefault(key, "")
	if raw == "" {
		return time.Duration(defMs) * time.Millisecond
	}
	var ms int
	if _, err := fmt.Sscanf(raw, "%d", &ms); err != nil || ms <= 0 {
		zap.S().Warnf("invalid %s=%q, falling back to %dms", key, raw, defMs)
		return time.Duration(defMs) * time.Millisecond
	}
	return time.Duration(ms) * time.Millisecond
}

func NewInvoiceServiceClient() (*InvoiceServiceClient, error) {
	host := getEnvOrDefault("INVOICE_SERVICE_HOST", "127.0.0.1")
	port := getEnvOrDefault("INVOICE_SERVICE_GRPC_PORT", "10041")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to invoice service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to invoice gRPC service at %s", target)

	return &InvoiceServiceClient{
		conn:   conn,
		client: pb.NewInvoiceServiceClient(conn),
	}, nil
}

func (c *InvoiceServiceClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *InvoiceServiceClient) ListBuyerInvoiceProfiles(ctx context.Context, req *pb.ListBuyerInvoiceProfilesRequest) (*pb.ListBuyerInvoiceProfilesResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListBuyerInvoiceProfiles(ctx, req)
}

func (c *InvoiceServiceClient) CreateBuyerInvoiceProfile(ctx context.Context, req *pb.CreateBuyerInvoiceProfileRequest) (*pb.BuyerInvoiceProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.CreateBuyerInvoiceProfile(ctx, req)
}

func (c *InvoiceServiceClient) UpdateBuyerInvoiceProfile(ctx context.Context, req *pb.UpdateBuyerInvoiceProfileRequest) (*pb.BuyerInvoiceProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.UpdateBuyerInvoiceProfile(ctx, req)
}

func (c *InvoiceServiceClient) DeleteBuyerInvoiceProfile(ctx context.Context, req *pb.DeleteBuyerInvoiceProfileRequest) (*pb.DeleteBuyerInvoiceProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.DeleteBuyerInvoiceProfile(ctx, req)
}

func (c *InvoiceServiceClient) SetDefaultBuyerInvoiceProfile(ctx context.Context, req *pb.SetDefaultBuyerInvoiceProfileRequest) (*pb.BuyerInvoiceProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.SetDefaultBuyerInvoiceProfile(ctx, req)
}

func (c *InvoiceServiceClient) GetOrderInvoice(ctx context.Context, req *pb.GetOrderInvoiceRequest) (*pb.GetOrderInvoiceResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetOrderInvoice(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceDocument(ctx context.Context, req *pb.GetInvoiceDocumentRequest) (*pb.GetInvoiceDocumentResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceDocument(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceDocumentFile(ctx context.Context, req *pb.GetInvoiceDocumentFileRequest) (*pb.GetInvoiceDocumentFileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceDocumentFile(ctx, req)
}

func (c *InvoiceServiceClient) ListBuyerInvoiceDocuments(ctx context.Context, req *pb.ListBuyerInvoiceDocumentsRequest) (*pb.ListBuyerInvoiceDocumentsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListBuyerInvoiceDocuments(ctx, req)
}

func (c *InvoiceServiceClient) GetBuyerInvoiceDocument(ctx context.Context, req *pb.GetBuyerInvoiceDocumentRequest) (*pb.GetInvoiceDocumentResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetBuyerInvoiceDocument(ctx, req)
}

func (c *InvoiceServiceClient) ResendInvoiceNotification(ctx context.Context, req *pb.ResendInvoiceNotificationRequest) (*pb.ResendInvoiceNotificationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ResendInvoiceNotification(ctx, req)
}

func (c *InvoiceServiceClient) ResendBuyerInvoiceNotification(ctx context.Context, req *pb.ResendBuyerInvoiceNotificationRequest) (*pb.ResendInvoiceNotificationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ResendBuyerInvoiceNotification(ctx, req)
}

func (c *InvoiceServiceClient) CreateInvoiceCorrection(ctx context.Context, req *pb.CreateInvoiceCorrectionRequest) (*pb.InvoiceCorrectionResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.CreateInvoiceCorrection(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceCorrection(ctx context.Context, req *pb.GetInvoiceCorrectionRequest) (*pb.InvoiceCorrectionResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceCorrection(ctx, req)
}

func (c *InvoiceServiceClient) CreateInvoiceComplaint(ctx context.Context, req *pb.CreateInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.CreateInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) ListOrderInvoiceComplaints(ctx context.Context, req *pb.ListOrderInvoiceComplaintsRequest) (*pb.ListInvoiceComplaintsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListOrderInvoiceComplaints(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceComplaint(ctx context.Context, req *pb.GetInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerInvoiceOverview(ctx context.Context, req *pb.GetSellerInvoiceOverviewRequest) (*pb.GetSellerInvoiceOverviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerInvoiceOverview(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerTaxProfile(ctx context.Context, req *pb.GetSellerTaxProfileRequest) (*pb.SellerTaxProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerTaxProfile(ctx, req)
}

func (c *InvoiceServiceClient) SaveSellerTaxProfileDraft(ctx context.Context, req *pb.SaveSellerTaxProfileDraftRequest) (*pb.SellerTaxProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.SaveSellerTaxProfileDraft(ctx, req)
}

func (c *InvoiceServiceClient) SubmitSellerTaxProfile(ctx context.Context, req *pb.SubmitSellerTaxProfileRequest) (*pb.SellerTaxProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.SubmitSellerTaxProfile(ctx, req)
}

func (c *InvoiceServiceClient) RequestSellerTaxExtension(ctx context.Context, req *pb.RequestSellerTaxExtensionRequest) (*pb.SellerTaxProfileResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RequestSellerTaxExtension(ctx, req)
}

func (c *InvoiceServiceClient) GetSelfIssueAttestation(ctx context.Context, req *pb.GetSelfIssueAttestationRequest) (*pb.SelfIssueAttestationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSelfIssueAttestation(ctx, req)
}

func (c *InvoiceServiceClient) AcceptSelfIssueAttestation(ctx context.Context, req *pb.AcceptSelfIssueAttestationRequest) (*pb.SelfIssueAttestationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.AcceptSelfIssueAttestation(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerProviderAccount(ctx context.Context, req *pb.GetSellerProviderAccountRequest) (*pb.SellerProviderAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerProviderAccount(ctx, req)
}

func (c *InvoiceServiceClient) PutSellerProviderCredentials(ctx context.Context, req *pb.PutSellerProviderCredentialsRequest) (*pb.SellerProviderAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.PutSellerProviderCredentials(ctx, req)
}

func (c *InvoiceServiceClient) VerifySellerProviderAccount(ctx context.Context, req *pb.VerifySellerProviderAccountRequest) (*pb.SellerProviderAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceCredentialTestDeadline)
	defer cancel()
	return c.client.VerifySellerProviderAccount(ctx, req)
}

func (c *InvoiceServiceClient) ActivateSellerProviderAccount(ctx context.Context, req *pb.ActivateSellerProviderAccountRequest) (*pb.SellerProviderAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ActivateSellerProviderAccount(ctx, req)
}

func (c *InvoiceServiceClient) RotateSellerProviderCredentials(ctx context.Context, req *pb.RotateSellerProviderCredentialsRequest) (*pb.SellerProviderAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RotateSellerProviderCredentials(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerReceiptAuthorization(ctx context.Context, req *pb.GetSellerReceiptAuthorizationRequest) (*pb.SellerReceiptAuthorizationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerReceiptAuthorization(ctx, req)
}

func (c *InvoiceServiceClient) ConfirmSellerReceiptAuthorization(ctx context.Context, req *pb.ConfirmSellerReceiptAuthorizationRequest) (*pb.SellerReceiptAuthorizationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ConfirmSellerReceiptAuthorization(ctx, req)
}

func (c *InvoiceServiceClient) ListSellerInvoiceDocuments(ctx context.Context, req *pb.ListSellerInvoiceDocumentsRequest) (*pb.ListSellerInvoiceDocumentsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListSellerInvoiceDocuments(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerInvoiceDocument(ctx context.Context, req *pb.GetSellerInvoiceDocumentRequest) (*pb.GetSellerInvoiceDocumentResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerInvoiceDocument(ctx, req)
}

func (c *InvoiceServiceClient) ListSellerReceivedInvoiceDocuments(ctx context.Context, req *pb.ListSellerReceivedInvoiceDocumentsRequest) (*pb.ListSellerReceivedInvoiceDocumentsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListSellerReceivedInvoiceDocuments(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerInvoiceJob(ctx context.Context, req *pb.GetSellerInvoiceJobRequest) (*pb.GetSellerInvoiceJobResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerInvoiceJob(ctx, req)
}

func (c *InvoiceServiceClient) ListSellerInvoiceComplaints(ctx context.Context, req *pb.ListSellerInvoiceComplaintsRequest) (*pb.ListInvoiceComplaintsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListSellerInvoiceComplaints(ctx, req)
}

func (c *InvoiceServiceClient) GetSellerInvoiceComplaint(ctx context.Context, req *pb.GetSellerInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetSellerInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) RespondSellerInvoiceComplaint(ctx context.Context, req *pb.RespondSellerInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RespondSellerInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceOverviewForAdmin(ctx context.Context, req *pb.GetInvoiceOverviewForAdminRequest) (*pb.GetInvoiceOverviewForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceOverviewForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListTaxReviewsForAdmin(ctx context.Context, req *pb.ListTaxReviewsForAdminRequest) (*pb.ListTaxReviewsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListTaxReviewsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) GetTaxReviewForAdmin(ctx context.Context, req *pb.GetTaxReviewForAdminRequest) (*pb.GetTaxReviewForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetTaxReviewForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) DecideTaxReviewForAdmin(ctx context.Context, req *pb.DecideTaxReviewForAdminRequest) (*pb.DecideTaxReviewForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.DecideTaxReviewForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) DecideTaxExtensionForAdmin(ctx context.Context, req *pb.DecideTaxExtensionForAdminRequest) (*pb.DecideTaxReviewForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.DecideTaxExtensionForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListProviderAccountsForAdmin(ctx context.Context, req *pb.ListProviderAccountsForAdminRequest) (*pb.ListProviderAccountsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListProviderAccountsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) GetProviderAccountForAdmin(ctx context.Context, req *pb.GetProviderAccountForAdminRequest) (*pb.GetProviderAccountForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetProviderAccountForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) HealthCheckProviderAccountForAdmin(ctx context.Context, req *pb.HealthCheckProviderAccountForAdminRequest) (*pb.GetProviderAccountForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceCredentialTestDeadline)
	defer cancel()
	return c.client.HealthCheckProviderAccountForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) DeactivateProviderAccountForAdmin(ctx context.Context, req *pb.DeactivateProviderAccountForAdminRequest) (*pb.DeactivateProviderAccountForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.DeactivateProviderAccountForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListProviderCutoversForAdmin(ctx context.Context, req *pb.ListProviderCutoversForAdminRequest) (*pb.ListProviderCutoversForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListProviderCutoversForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListInvoiceDocumentsForAdmin(ctx context.Context, req *pb.ListInvoiceDocumentsForAdminRequest) (*pb.ListInvoiceDocumentsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListInvoiceDocumentsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceDocumentForAdmin(ctx context.Context, req *pb.GetInvoiceDocumentForAdminRequest) (*pb.GetInvoiceDocumentForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceDocumentForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ResendInvoiceNotificationForAdmin(ctx context.Context, req *pb.ResendInvoiceNotificationForAdminRequest) (*pb.ResendInvoiceNotificationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ResendInvoiceNotificationForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListInvoiceJobsForAdmin(ctx context.Context, req *pb.ListInvoiceJobsForAdminRequest) (*pb.ListInvoiceJobsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListInvoiceJobsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceJobForAdmin(ctx context.Context, req *pb.GetInvoiceJobForAdminRequest) (*pb.GetInvoiceJobForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceJobForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) RetryInvoiceJobForAdmin(ctx context.Context, req *pb.RetryInvoiceJobForAdminRequest) (*pb.InvoiceJobMutationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RetryInvoiceJobForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ResumeInvoiceDocumentForAdmin(ctx context.Context, req *pb.ResumeInvoiceDocumentForAdminRequest) (*pb.InvoiceJobMutationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ResumeInvoiceDocumentForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) CancelInvoiceJobForAdmin(ctx context.Context, req *pb.CancelInvoiceJobForAdminRequest) (*pb.InvoiceJobMutationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.CancelInvoiceJobForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) RequestManualUnlockForAdmin(ctx context.Context, req *pb.RequestManualUnlockForAdminRequest) (*pb.ManualUnlockResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RequestManualUnlockForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ApproveManualUnlockForAdmin(ctx context.Context, req *pb.ApproveManualUnlockForAdminRequest) (*pb.ManualUnlockResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ApproveManualUnlockForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ReportManualResultForAdmin(ctx context.Context, req *pb.ReportManualResultForAdminRequest) (*pb.InvoiceJobMutationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ReportManualResultForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) CreateManualIssuanceForAdmin(ctx context.Context, req *pb.CreateManualIssuanceForAdminRequest) (*pb.CreateManualIssuanceForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.CreateManualIssuanceForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListInvoiceComplaintsForAdmin(ctx context.Context, req *pb.ListInvoiceComplaintsForAdminRequest) (*pb.ListInvoiceComplaintsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListInvoiceComplaintsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) GetInvoiceComplaintForAdmin(ctx context.Context, req *pb.GetInvoiceComplaintForAdminRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.GetInvoiceComplaintForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ActOnInvoiceComplaintForAdmin(ctx context.Context, req *pb.ActOnInvoiceComplaintForAdminRequest) (*pb.ActOnInvoiceComplaintForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ActOnInvoiceComplaintForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListInvoiceAuditLogsForAdmin(ctx context.Context, req *pb.ListInvoiceAuditLogsForAdminRequest) (*pb.ListInvoiceAuditLogsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListInvoiceAuditLogsForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ReportExternalIssuance(ctx context.Context, req *pb.ReportExternalIssuanceRequest) (*pb.GetSellerInvoiceJobResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ReportExternalIssuance(ctx, req)
}

func (c *InvoiceServiceClient) RejectInvoiceComplaintResponse(ctx context.Context, req *pb.RejectInvoiceComplaintResponseRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RejectInvoiceComplaintResponse(ctx, req)
}

func (c *InvoiceServiceClient) WithdrawInvoiceComplaint(ctx context.Context, req *pb.WithdrawInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.WithdrawInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) ReopenInvoiceComplaint(ctx context.Context, req *pb.ReopenInvoiceComplaintRequest) (*pb.InvoiceComplaintResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ReopenInvoiceComplaint(ctx, req)
}

func (c *InvoiceServiceClient) ReactivateProviderAccountForAdmin(ctx context.Context, req *pb.ReactivateProviderAccountForAdminRequest) (*pb.GetProviderAccountForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceCredentialTestDeadline)
	defer cancel()
	return c.client.ReactivateProviderAccountForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) RevokeProviderAccountForAdmin(ctx context.Context, req *pb.RevokeProviderAccountForAdminRequest) (*pb.RevokeProviderAccountForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.RevokeProviderAccountForAdmin(ctx, req)
}

func (c *InvoiceServiceClient) ListOrderExternalIssuances(ctx context.Context, req *pb.ListOrderExternalIssuancesRequest) (*pb.ListOrderExternalIssuancesResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, invoiceDeadline)
	defer cancel()
	return c.client.ListOrderExternalIssuances(ctx, req)
}
