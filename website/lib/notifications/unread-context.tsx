"use client";

import { StateRefreshHint } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { useQueryClient } from "@tanstack/react-query";
import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { invalidateNotificationLists } from "@/lib/notifications/cache";
import {
	NOTIFICATION_SIGNAL_EVENT,
	type NotificationSignalEventDetail,
	SELLER_WORKSPACE_SIGNAL_EVENT,
	type SellerWorkspaceSignalEventDetail,
} from "@/lib/notifications/events";
import { audienceForRole } from "@/lib/notifications/inbox";
import {
	type UnreadCountState,
	useUnreadCount,
} from "@/lib/notifications/useUnreadCount";
import {
	type NotificationSignal,
	watchNotifications,
} from "@/lib/notifications/watch";
import { queryKeys } from "@/lib/query/keys";
import type { SseConnectionStatus } from "@/lib/sse/client";

const ALL_STATE_REFRESH_HINTS: number[] = [
	StateRefreshHint.ORDER,
	StateRefreshHint.AFTER_SALE,
	StateRefreshHint.SELLER_STATUS,
];

function dispatchSellerWorkspace(
	kind: SellerWorkspaceSignalEventDetail["kind"],
) {
	const detail: SellerWorkspaceSignalEventDetail = { kind };
	window.dispatchEvent(
		new CustomEvent(SELLER_WORKSPACE_SIGNAL_EVENT, { detail }),
	);
}

const NotificationUnreadContext = React.createContext<UnreadCountState | null>(
	null,
);

const NotificationStreamStatusContext =
	React.createContext<SseConnectionStatus>("idle");

export function NotificationUnreadProvider({
	children,
}: {
	children: React.ReactNode;
}) {
	const { activeRole, status } = useAuth();
	const signedIn = status === "signedIn";
	const identity = useQueryIdentity();
	const queryClient = useQueryClient();
	const resetSignal = `${identity.accountId ?? "anon"}:${activeRole ?? "none"}`;
	const streamEnabled =
		signedIn && identity.accountId !== null && activeRole !== null;
	const audience = audienceForRole(activeRole ?? "buyer");
	const unread = useUnreadCount({
		enabled: streamEnabled,
		audience,
		resetSignal,
	});
	const unreadRef = React.useRef(unread);
	unreadRef.current = unread;

	const activeListInvalidationPendingRef = React.useRef(false);
	const invalidateActiveLists = React.useCallback(() => {
		if (activeListInvalidationPendingRef.current) return;
		activeListInvalidationPendingRef.current = true;
		queueMicrotask(() => {
			activeListInvalidationPendingRef.current = false;
			void invalidateNotificationLists(queryClient, identity, "active");
		});
	}, [identity, queryClient]);

	const invalidateRef = React.useRef(invalidateActiveLists);
	invalidateRef.current = invalidateActiveLists;

	const buyerAfterSalesRef = React.useRef(() => {});
	buyerAfterSalesRef.current = () => {
		void queryClient.invalidateQueries({
			queryKey: queryKeys.buyer.orderingAll(identity),
		});
		void queryClient.invalidateQueries({
			queryKey: queryKeys.buyer.afterSales(identity).slice(0, -1),
		});
	};

	const [streamStatus, setStreamStatus] =
		React.useState<SseConnectionStatus>("idle");
	React.useEffect(() => {
		void resetSignal;
		if (!streamEnabled) {
			setStreamStatus("idle");
			return;
		}
		const handle = watchNotifications(
			audience,
			(signal: NotificationSignal) => {
				if (signal.type === "inbox") {
					unreadRef.current.setCount(signal.unreadCount);
					invalidateRef.current();
					if (signal.hints.includes(StateRefreshHint.AFTER_SALE)) {
						buyerAfterSalesRef.current();
					}
					const detail: NotificationSignalEventDetail = {
						unreadCount: signal.unreadCount,
						latestInboxItemId: signal.latestInboxItemId,
						newInboxItemIds: signal.newInboxItemIds,
						newItemsTruncated: signal.newItemsTruncated,
						hints: signal.hints,
					};
					window.dispatchEvent(
						new CustomEvent(NOTIFICATION_SIGNAL_EVENT, { detail }),
					);
				} else if (signal.type === "sellerWorkspace") {
					dispatchSellerWorkspace("change");
				} else if (signal.type === "reconnected" && signal.afterAbnormalEnd) {
					void unreadRef.current.refresh();
					invalidateRef.current();
					buyerAfterSalesRef.current();
					const detail: NotificationSignalEventDetail = {
						hints: ALL_STATE_REFRESH_HINTS,
					};
					window.dispatchEvent(
						new CustomEvent(NOTIFICATION_SIGNAL_EVENT, { detail }),
					);
					dispatchSellerWorkspace("reconnected");
				}
			},
			setStreamStatus,
		);
		const resume = () => {
			if (document.hidden) return;
			handle.resume();
		};
		window.addEventListener("focus", resume);
		window.addEventListener("online", resume);
		document.addEventListener("visibilitychange", resume);
		return () => {
			window.removeEventListener("focus", resume);
			window.removeEventListener("online", resume);
			document.removeEventListener("visibilitychange", resume);
			handle.stop();
		};
	}, [audience, resetSignal, streamEnabled]);

	const unavailableRecoveryRef = React.useRef<string | null>(null);
	React.useEffect(() => {
		if (streamStatus !== "unavailable") {
			unavailableRecoveryRef.current = null;
			return;
		}
		if (unavailableRecoveryRef.current === resetSignal) return;
		unavailableRecoveryRef.current = resetSignal;
		void unreadRef.current.refresh();
		invalidateActiveLists();
	}, [invalidateActiveLists, resetSignal, streamStatus]);

	return (
		<NotificationUnreadContext.Provider value={unread}>
			<NotificationStreamStatusContext.Provider value={streamStatus}>
				{children}
			</NotificationStreamStatusContext.Provider>
		</NotificationUnreadContext.Provider>
	);
}

export function useNotificationStreamStatus(): SseConnectionStatus {
	return React.useContext(NotificationStreamStatusContext);
}

export function useNotificationUnread(): UnreadCountState {
	const ctx = React.useContext(NotificationUnreadContext);
	if (ctx) return ctx;
	return {
		count: 0,
		loading: false,
		baselineReady: false,
		refresh: async () => {},
		setCount: () => {},
		decrement: () => {},
		increment: () => {},
	};
}
