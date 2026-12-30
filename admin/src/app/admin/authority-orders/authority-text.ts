import {
	AuthorityHoldExtensionCause,
	type AuthorityOrder,
	AuthorityOrderKind,
	AuthorityOrderState,
	type AuthorityOrderTarget,
	AuthorityStoreCoverage,
	AuthorityTargetNoticeKind,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/authority_order_pb";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { formatDate as formatCalendarDate } from "@hawkr/api/proto/date";
import {
	measureKindLabel,
	measureStateBadge,
} from "@/app/admin/merchants/[id]/measure";
import { unknownText } from "@/lib/ui-text";

export function calendarDateText(
	date: { year: number; month: number; day: number } | undefined,
): string {
	const iso = formatCalendarDate(date);
	return iso === "" ? "-" : iso.replaceAll("-", "/");
}

export function derivedMeasureText(
	measure: Pick<Measure, "id" | "kind" | "state">,
): string {
	return `${measureKindLabel(measure.kind)}・${measureStateBadge(measure.state, measure.kind).label}・措施 ${measure.id}`;
}

function textOf<E extends number>(
	table: Partial<Record<E, string>>,
	value: E,
): string {
	return table[value] ?? unknownText();
}

const KIND_TEXT: Record<
	Exclude<AuthorityOrderKind, AuthorityOrderKind.UNSPECIFIED>,
	string
> = {
	[AuthorityOrderKind.RESTRICT_PRODUCT]: "限制或移除商品",
	[AuthorityOrderKind.DATA_REQUEST]: "調取資料",
	[AuthorityOrderKind.SUSPEND_ACCOUNT]: "暫停帳號",
	[AuthorityOrderKind.OTHER]: "其他",
};

export const AUTHORITY_KIND_OPTIONS: readonly Exclude<
	AuthorityOrderKind,
	AuthorityOrderKind.UNSPECIFIED
>[] = [
	AuthorityOrderKind.RESTRICT_PRODUCT,
	AuthorityOrderKind.DATA_REQUEST,
	AuthorityOrderKind.SUSPEND_ACCOUNT,
	AuthorityOrderKind.OTHER,
];

export function authorityKindText(kind: AuthorityOrderKind): string {
	return textOf<AuthorityOrderKind>(KIND_TEXT, kind);
}

export const AUTHORITY_REVOKE_TEXT = {
	state: "已撤銷登記",

	action: "撤銷登記",
	description:
		"只在登記錯誤時撤銷（例如對象或文號登記錯了）。撤銷之後這筆來函的保存解除，不再是處理中，也不能再當作措施的來源；紀錄會保留。正確的來函請另外登記。",
	reasonLabel: "原因",

	already: "這筆來函先前已撤銷登記。",

	tab: "已撤銷登記",
	timeColumn: "撤銷時間",

	holdReleased: "撤銷登記時解除",
} as const;

export function revokedText(time: string, reason: string): string {
	return `已於 ${time} 撤銷登記：${reason}`;
}

const STATE_TEXT: Record<
	Exclude<AuthorityOrderState, AuthorityOrderState.UNSPECIFIED>,
	string
> = {
	[AuthorityOrderState.OPEN]: "處理中",
	[AuthorityOrderState.COMPLETED]: "已完成",
	[AuthorityOrderState.REVOKED]: AUTHORITY_REVOKE_TEXT.state,
};

export function authorityStateText(state: AuthorityOrderState): string {
	return textOf<AuthorityOrderState>(STATE_TEXT, state);
}

const COVERAGE_TEXT: Record<
	Exclude<AuthorityStoreCoverage, AuthorityStoreCoverage.UNSPECIFIED>,
	string
> = {
	[AuthorityStoreCoverage.HELD]: "保存中",
	[AuthorityStoreCoverage.PURGED_BEFORE_REGISTRATION]:
		"登記之前已依保留期限清除，收款帳戶可能也已在金流商關閉",
	[AuthorityStoreCoverage.HOLD_ENDED]: "保存期限已過",
	[AuthorityStoreCoverage.PURGED_AFTER_HOLD_ENDED]:
		"保存期限已過，個資已依保留期限清除",
	[AuthorityStoreCoverage.HOLD_RELEASED_BY_REVOCATION]: "撤銷登記時解除保存",
};

export function authorityCoverageText(
	coverage: AuthorityStoreCoverage,
): string {
	return textOf<AuthorityStoreCoverage>(COVERAGE_TEXT, coverage);
}

export const MISSING_EVIDENCE_TITLE = "部分證據已清除";

export function missingEvidenceText(productIds: readonly string[]): string {
	return `延長保存期限時，下列商品的證據快照已經清除，無法復原：${productIds.map((id) => `商品 ${id}`).join("、")}`;
}

export function noSellerDataText(holdActive: boolean): string {
	return holdActive
		? "這個帳號在平台沒有店家資料；買家與帳號資料保存中。"
		: "這個帳號在平台沒有店家資料。";
}

export const CLEARING_STARTED_TEXT =
	"登記時這個帳號的資料已開始清除，保存的內容可能不完整。";

const NOTICE_KIND_TEXT: Record<
	Exclude<AuthorityTargetNoticeKind, AuthorityTargetNoticeKind.UNSPECIFIED>,
	string
> = {
	[AuthorityTargetNoticeKind.NOTIFIED]: "已告知",
	[AuthorityTargetNoticeKind.WITHHELD]: "機關要求暫不告知",
	[AuthorityTargetNoticeKind.MEASURE_IS_NOTICE]: "由措施告知",
};

export const NOTICE_KIND_OPTIONS: readonly Exclude<
	AuthorityTargetNoticeKind,
	AuthorityTargetNoticeKind.UNSPECIFIED
>[] = [
	AuthorityTargetNoticeKind.NOTIFIED,
	AuthorityTargetNoticeKind.WITHHELD,
	AuthorityTargetNoticeKind.MEASURE_IS_NOTICE,
];

export function authorityNoticeKindText(
	kind: AuthorityTargetNoticeKind,
): string {
	return textOf<AuthorityTargetNoticeKind>(NOTICE_KIND_TEXT, kind);
}

export const MEASURE_NOTICE_CONDITION_TEXT =
	"只限暫停帳號或限制商品，而且已經從這份來函建立措施。";

export const WITHHELD_FOLLOW_UP_TEXT =
	"機關要求暫不告知；到了確認日期請向機關確認能否告知。";

export const DATA_PROVIDE_NOTE_TEXT = "保存期限會延到提供後 6 個月。";

const AUTO_EXTENSION_TEXT = "自動延長：提供資料之後 6 個月";

export function holdExtensionText(extension: {
	createTime: string;
	adminId: string;
	fromTime: string;
	toTime: string;
	cause: AuthorityHoldExtensionCause;
	reason: string;
}): string {
	const why =
		extension.cause === AuthorityHoldExtensionCause.DATA_PROVIDED
			? AUTO_EXTENSION_TEXT
			: extension.reason;
	return `${extension.createTime}・${extension.adminId}：保存到 ${extension.fromTime} → ${extension.toTime}（${why}）`;
}

export function holdUntilText(
	time: string,
	holdActive: boolean,
	revoked = false,
): string {
	const status = revoked
		? AUTHORITY_REVOKE_TEXT.holdReleased
		: holdActive
			? "保存中"
			: "已到期";
	return `保存到 ${time}（${status}）`;
}

export function targetLabel(target: AuthorityOrderTarget): string {
	if (target.storeId === "") return `帳號 ${target.accountId} 的全部店家`;
	const store = target.coveredStores.find((s) => s.storeId === target.storeId);
	return store?.storeName || target.storeName || target.storeId;
}

export function namedStoresText(
	order: Pick<AuthorityOrder, "targets">,
): string {
	const names = new Map<string, string>();
	for (const target of order.targets) {
		for (const store of target.coveredStores) {
			if (!names.has(store.storeId)) {
				names.set(store.storeId, store.storeName || store.storeId);
			}
		}
	}
	if (names.size === 0) {
		return order.targets.length === 0 ? "-" : targetLabel(order.targets[0]);
	}
	const [first] = names.values();
	return names.size === 1 ? first : `${first} 等 ${names.size} 家`;
}

export interface MeasureStoreOption {
	storeId: string;
	accountId: string;
	label: string;
}

export type MeasureStoreFlag = "canCreateMeasure" | "canCreateTermination";

export function measureStoreOptions(
	order: Pick<AuthorityOrder, "targets">,
	flag: MeasureStoreFlag,
): MeasureStoreOption[] {
	const seen = new Set<string>();
	const out: MeasureStoreOption[] = [];
	for (const target of order.targets) {
		for (const store of target.coveredStores) {
			if (!store[flag] || seen.has(store.storeId)) continue;
			seen.add(store.storeId);
			out.push({
				storeId: store.storeId,
				accountId: target.accountId,
				label: `${target.accountId}・${store.storeName || store.storeId}`,
			});
		}
	}
	return out;
}
