import { KYCStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerKYCStatus } from "@hawkr/ui-text/keys";
import { staffTextOrUnknown } from "@/lib/ui-text";

export function kycStatusText(status: KYCStatus | undefined): string {
	if (status === undefined) return "尚未申請";
	return staffTextOrUnknown(sellerKYCStatus(status));
}

export function isKycApproved(status: KYCStatus | undefined): boolean {
	return status === KYCStatus.KYC_STATUS_APPROVED;
}
