import type {
	NotificationCategory as NotificationCategoryType,
	PreferenceEntry,
} from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { notificationNotificationCategory } from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export interface NotificationFilterOption {
	value: NotificationCategoryType | 0;
	label: string;
}

export function buildNotificationFilters(
	ut: UiText,
	entries: PreferenceEntry[],
): NotificationFilterOption[] {
	const seen = new Set<NotificationCategoryType>();
	const options: NotificationFilterOption[] = [{ value: 0, label: "全部" }];
	for (const entry of entries) {
		if (seen.has(entry.category)) continue;
		seen.add(entry.category);
		const label = optionalText(
			ut,
			notificationNotificationCategory(entry.category),
		);
		if (label === undefined) continue;
		options.push({ value: entry.category, label });
	}
	return options;
}
