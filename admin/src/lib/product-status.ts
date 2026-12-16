import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { MaterialSymbolName } from "@hawkr/icons/material-symbol";
import { catalogProductStatus } from "@hawkr/ui-text/keys";
import type { BadgeVariant } from "@/components/UI";
import { staffTextOrUnknown } from "@/lib/ui-text";

export interface StatusMeta {
	className: string;

	badgeVariant: BadgeVariant;
	icon: MaterialSymbolName;
}

const STATUS_META: Readonly<Partial<Record<ProductStatus, StatusMeta>>> = {
	[ProductStatus.DRAFT]: {
		className: "pending",
		badgeVariant: "gray",
		icon: "edit_document",
	},
	[ProductStatus.ACTIVE]: {
		className: "approved",
		badgeVariant: "success",
		icon: "check_circle",
	},
	[ProductStatus.ARCHIVED]: {
		className: "disabled",
		badgeVariant: "warning",
		icon: "cancel",
	},
};

export const UNKNOWN_STATUS_META: StatusMeta = {
	className: "rejected",
	badgeVariant: "danger",
	icon: "help",
};

export function getStatusMeta(status: ProductStatus): StatusMeta {
	return STATUS_META[status] ?? UNKNOWN_STATUS_META;
}

export function productStatusText(status: ProductStatus): string {
	return staffTextOrUnknown(catalogProductStatus(status));
}
