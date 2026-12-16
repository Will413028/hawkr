export const NOTIFICATION_SIGNAL_EVENT = "hk:notification:signal";

export interface NotificationSignalEventDetail {
	unreadCount?: number;
	latestInboxItemId?: string;

	newInboxItemIds?: string[];

	newItemsTruncated?: boolean;

	hints: number[];
}

export const SELLER_WORKSPACE_SIGNAL_EVENT = "hk:notification:seller-workspace";

export interface SellerWorkspaceSignalEventDetail {
	kind: "change" | "reconnected";
}
