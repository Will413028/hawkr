import type { MessageInitShape } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import type {
	ListMeasuresRequestSchema,
	Measure,
	MeasureRequest,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	MeasureRequestKind,
	MeasureRequestState,
	MeasureState,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";

import { moderationMeasureRequestKind } from "@hawkr/ui-text/keys";
import {
	formatStaff,
	moderationMeasureRequestStateWithKindStaff,
} from "@hawkr/ui-text/zh-TW";
import { staffTextOrUnknown, unknownText } from "@/lib/ui-text";

export type MeasureTabKey = "pending" | "review-due" | "active" | "all";

export interface MeasureListTab {
	key: MeasureTabKey;
	label: string;
	emptyText: string;

	filter: Pick<
		MessageInitShape<typeof ListMeasuresRequestSchema>,
		"requestState" | "reviewDue" | "state"
	>;
}

export const MEASURE_LIST_TABS: readonly MeasureListTab[] = [
	{
		key: "pending",
		label: "待裁定",
		emptyText: "沒有待裁定的申覆或解除請求",
		filter: { requestState: MeasureRequestState.PENDING },
	},
	{
		key: "review-due",
		label: "複審到期",
		emptyText: "沒有到期的複審",
		filter: { reviewDue: true },
	},
	{
		key: "active",
		label: "生效中",
		emptyText: "尚無措施紀錄",
		filter: { state: MeasureState.ACTIVE },
	},
	{
		key: "all",
		label: "全部",
		emptyText: "尚無措施紀錄",
		filter: {},
	},
];

export function measureListRequest(
	tab: MeasureListTab,
	pageToken: string,
	pageSize: number,
): MessageInitShape<typeof ListMeasuresRequestSchema> {
	return { ...tab.filter, pageToken, pageSize };
}

export function requestKindLabel(kind: MeasureRequestKind): string {
	return staffTextOrUnknown(moderationMeasureRequestKind(kind));
}

export function requestStateText(
	request: Pick<MeasureRequest, "kind" | "state">,
): string {
	if (
		request.kind === MeasureRequestKind.UNSPECIFIED ||
		request.state === MeasureRequestState.UNSPECIFIED
	) {
		return unknownText();
	}
	const message = moderationMeasureRequestStateWithKindStaff(request.state, {
		kind: request.kind,
	});
	return message ? formatStaff(message) : unknownText();
}

export function pendingRequestOf(
	measure: Pick<Measure, "requests">,
): MeasureRequest | undefined {
	return measure.requests.find((r) => r.state === MeasureRequestState.PENDING);
}

const DAY_MS = 24 * 60 * 60 * 1000;

export function waitingDays(submitTime: Date, now: Date): number {
	return Math.max(
		0,
		Math.floor((now.getTime() - submitTime.getTime()) / DAY_MS),
	);
}

export function waitingText(days: number): string {
	return days === 0 ? "今天提出" : `已等候 ${days} 天`;
}

export function rowWaitingText(
	measure: Pick<Measure, "requests">,
	now: Date,
): string | undefined {
	const submit = pendingRequestOf(measure)?.submitTime;
	return submit
		? waitingText(waitingDays(timestampDate(submit), now))
		: undefined;
}

export function measureSubjectText(
	measure: Pick<Measure, "storeName" | "storeId" | "buyerId">,
): string {
	if (measure.buyerId) return `買家 ${measure.buyerId}`;
	return measure.storeName || `店家 ${measure.storeId}`;
}
