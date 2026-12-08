import type { QueryClient } from "@tanstack/react-query";
import type { QueryIdentity } from "@/lib/query/keys";
import { queryKeys } from "@/lib/query/keys";

export type NotificationListRefetchType = "active" | "all" | "none";

export function invalidateNotificationLists(
	queryClient: QueryClient,
	identity: QueryIdentity,
	refetchType: NotificationListRefetchType,
) {
	return queryClient.invalidateQueries({
		queryKey: queryKeys.notifications.lists(identity),
		refetchType,
	});
}
