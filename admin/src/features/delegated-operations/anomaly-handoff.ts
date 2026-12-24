export const ANOMALY_TAB_KEYS = [
	"payments",
	"refunds",
	"grants",
	"disputes",
] as const;

export type AnomalyTabKey = (typeof ANOMALY_TAB_KEYS)[number];

export interface AnomalyHandoff {
	tab: AnomalyTabKey | null;

	storeId: string | null;

	orderNo: string | null;

	disputeId: string | null;
}

export const EMPTY_ANOMALY_HANDOFF: AnomalyHandoff = {
	tab: null,
	storeId: null,
	orderNo: null,
	disputeId: null,
};

export function parseAnomalyHandoff(
	params: URLSearchParams | null | undefined,
): AnomalyHandoff {
	if (!params) return EMPTY_ANOMALY_HANDOFF;
	const tab = params.get("tab");
	return {
		tab: (ANOMALY_TAB_KEYS as readonly string[]).includes(tab ?? "")
			? (tab as AnomalyTabKey)
			: null,
		storeId: clean(params.get("store_id")),
		orderNo: clean(params.get("order_no")),
		disputeId: clean(params.get("dispute_id")),
	};
}

function clean(value: string | null): string | null {
	const trimmed = (value ?? "").trim();
	return trimmed === "" ? null : trimmed;
}
