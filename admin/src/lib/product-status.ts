import type { MaterialSymbolName } from "@hawkr/icons/material-symbol";
import type { BadgeVariant } from "@/components/UI";
import { ProductStatus } from "@/lib/codemeta";

export interface StatusMeta {
	className: string;

	badgeVariant: BadgeVariant;
	icon: MaterialSymbolName;
}

const STATUS_META: Record<string, StatusMeta> = {
	[ProductStatus.DRAFT]: {
		className: "pending",
		badgeVariant: "gray",
		icon: "edit_document",
	},
	[ProductStatus.PENDING_REVIEW]: {
		className: "info",
		badgeVariant: "info",
		icon: "schedule",
	},
	[ProductStatus.INACTIVE]: {
		className: "disabled",
		badgeVariant: "warning",
		icon: "cancel",
	},
	[ProductStatus.ACTIVE]: {
		className: "approved",
		badgeVariant: "success",
		icon: "check_circle",
	},
};

export const UNKNOWN_STATUS_META: StatusMeta = {
	className: "rejected",
	badgeVariant: "danger",
	icon: "help",
};

export function getStatusMeta(status: string): StatusMeta {
	return STATUS_META[status] ?? UNKNOWN_STATUS_META;
}
