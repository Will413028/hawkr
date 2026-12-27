import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type { EnforcedMeasure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { measureKindLabel } from "@/app/admin/merchants/[id]/measure";
import { formatDateTimeShort, formatIsoDate } from "@/lib/format";
import { firstPage, type PageTokens } from "@/lib/keyset-pages";

export function formatCreateDate(ts: Timestamp | undefined): string {
	return ts ? formatIsoDate(timestampDate(ts)) : "-";
}

export function accountSearch(keyword: string): {
	query: string;
	email: string;
} {
	const text = keyword.trim();
	return text.includes("@")
		? { query: "", email: text }
		: { query: text, email: "" };
}

export const MEMBER_TABS = [
	{ key: "all", label: "全部", kinds: [] },
	{
		key: "restricted",
		label: "受限中",
		kinds: [MeasureKind.BUYER_RESTRICTION],
	},
	{
		key: "suspended",
		label: "停權中",
		kinds: [MeasureKind.ACCOUNT_SUSPENSION],
	},
] as const;

export type MemberTab = (typeof MEMBER_TABS)[number];

export interface MemberListState {
	tab: MemberTab;
	keyword: string;
	pageTokens: PageTokens;
}

export function parseMemberList(params: URLSearchParams): MemberListState {
	return {
		tab: MEMBER_TABS.find((t) => t.key === params.get("tab")) ?? MEMBER_TABS[0],
		keyword: params.get("q") ?? "",
		pageTokens: [...firstPage(), ...params.getAll("p")],
	};
}

export function memberListHref(state: MemberListState): string {
	const params = new URLSearchParams();
	if (state.tab.key !== "all") params.set("tab", state.tab.key);
	if (state.keyword) params.set("q", state.keyword);
	for (const token of state.pageTokens.slice(1)) params.append("p", token);
	const query = params.toString();
	return query ? `/admin/members?${query}` : "/admin/members";
}

export function buyerHref(accountId: string, listHref?: string): string {
	const query = listHref?.includes("?")
		? `?list=${encodeURIComponent(listHref.slice(listHref.indexOf("?") + 1))}`
		: "";
	return `/admin/members/${encodeURIComponent(accountId)}${query}`;
}

export function memberListReturnHref(query: string | null): string {
	return query ? `/admin/members?${query}` : "/admin/members";
}

export function enforcedMeasureText(
	measure: Pick<EnforcedMeasure, "kind" | "endTime">,
): string {
	const end = measure.endTime
		? `到期 ${formatDateTimeShort(timestampDate(measure.endTime))}`
		: "直到解除";
	return `${measureKindLabel(measure.kind)}・${end}`;
}
