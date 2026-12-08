import { DeliveryFailureReason } from "@hawkr/api/gen/hawkr/admin/notification/v1alpha1/notification_pb";
import type { NotificationChannel } from "@hawkr/api/gen/hawkr/notification/v1alpha1/notification_pb";
import { notificationNotificationChannel } from "@hawkr/ui-text/keys";
import { staffTextOrUnknown, unknownText } from "./ui-text";

export const UNREACHED_DAYS = 7;

const FAILURE_REASON_TEXT: Partial<Record<DeliveryFailureReason, string>> = {
	[DeliveryFailureReason.RECIPIENT_GONE]: "收件人已刪除或退場",
	[DeliveryFailureReason.INTENT_MISSING]: "通知意圖已被清除",
	[DeliveryFailureReason.TYPE_UNREGISTERED]: "通知型別已不存在",
	[DeliveryFailureReason.RENDER_FAILED]: "文字組裝失敗",
	[DeliveryFailureReason.NO_DEVICE_TOKEN]: "沒有可推播的裝置",
	[DeliveryFailureReason.TOKEN_UNREGISTERED]: "裝置 token 已失效",
	[DeliveryFailureReason.PUSH_REJECTED]: "推播服務拒絕",
	[DeliveryFailureReason.NO_EMAIL_ADDRESS]: "沒有已驗證的信箱",
	[DeliveryFailureReason.EMAIL_SUPPRESSED]: "信箱在停寄名單",
	[DeliveryFailureReason.EMAIL_REJECTED]: "寄信服務拒絕",
	[DeliveryFailureReason.RETRIES_EXHAUSTED]: "暫時性失敗用盡重試次數",
	[DeliveryFailureReason.NO_LONGER_VALID]: "來源事實已不成立，刻意不送",
	[DeliveryFailureReason.CHANNEL_UNSUPPORTED]: "渠道不支援",
};

export function failureReasonText(reason: DeliveryFailureReason): string {
	return FAILURE_REASON_TEXT[reason] ?? unknownText();
}

export function channelResultText(
	channel: NotificationChannel,
	reason: DeliveryFailureReason,
): string {
	return `${staffTextOrUnknown(notificationNotificationChannel(channel))}：${failureReasonText(reason)}`;
}
