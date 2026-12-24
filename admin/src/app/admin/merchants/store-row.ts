import type { StoreListItem } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import {
	KYCStatus,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	areaNames,
	formatArea,
	hasRegionDataset,
} from "@hawkr/twaddr/postal-address";
import { kycStatusText } from "@/lib/kyc-status";

export type BadgeVariant = "success" | "warning" | "danger" | "gray";

export interface RowState {
	isActive: boolean;

	isPending: boolean;

	isRejected: boolean;
}

export function rowState(item: StoreListItem): RowState {
	return {
		isActive: item.store?.status === StoreStatus.ACTIVE,
		isPending: item.kycStatus === KYCStatus.KYC_STATUS_SUBMITTED,
		isRejected: item.kycStatus === KYCStatus.KYC_STATUS_REJECTED,
	};
}

const KYC_VARIANT: Readonly<Partial<Record<KYCStatus, BadgeVariant>>> = {
	[KYCStatus.KYC_STATUS_DRAFT]: "gray",
	[KYCStatus.KYC_STATUS_SUBMITTED]: "warning",
	[KYCStatus.KYC_STATUS_REJECTED]: "danger",
	[KYCStatus.KYC_STATUS_APPROVED]: "success",
	[KYCStatus.KYC_STATUS_CANCELLED]: "gray",
};

export function kycBadge(status: KYCStatus | undefined): {
	label: string;
	variant: BadgeVariant;
} {
	return {
		label: kycStatusText(status),
		variant: status === undefined ? "gray" : (KYC_VARIANT[status] ?? "gray"),
	};
}

export function rowBadge(item: StoreListItem): {
	label: string;
	variant: BadgeVariant;
} {
	if (item.store?.status === StoreStatus.CLOSED) {
		return { label: "已關閉", variant: "gray" };
	}
	if (item.suspended) {
		return { label: "停權中", variant: "danger" };
	}
	if (item.store?.status === StoreStatus.PENDING_DELETION) {
		return { label: "等待刪除", variant: "warning" };
	}
	return kycBadge(item.kycStatus);
}

export function rowLocation(item: StoreListItem): string {
	const address = item.store?.address;
	if (!address || !hasRegionDataset(address.regionCode)) return "-";
	return areaNames(address).locality ? formatArea(address, "zh-TW") : "-";
}
