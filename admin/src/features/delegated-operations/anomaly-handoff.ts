export const ANOMALY_TAB_KEYS = [
	"orders",
	"payments",
	"refunds",
	"grants",
] as const;

export type AnomalyTabKey = (typeof ANOMALY_TAB_KEYS)[number];

export interface AnomalyHandoff {
	tab: AnomalyTabKey | null;

	storeId: string | null;

	orderNo: string | null;

	status: string | null;
}

export const EMPTY_ANOMALY_HANDOFF: AnomalyHandoff = {
	tab: null,
	storeId: null,
	orderNo: null,
	status: null,
};

export function parseAnomalyHandoff(
	params: URLSearchParams | null | undefined,
): AnomalyHandoff {
	if (!params) return EMPTY_ANOMALY_HANDOFF;
	const tab = params.get("tab");
	const status = clean(params.get("status"));
	return {
		tab: (ANOMALY_TAB_KEYS as readonly string[]).includes(tab ?? "")
			? (tab as AnomalyTabKey)
			: null,
		storeId: clean(params.get("store_id")),
		orderNo: clean(params.get("order_no")),
		status: status !== null && /^\d+$/.test(status) ? status : null,
	};
}

function clean(value: string | null): string | null {
	const trimmed = (value ?? "").trim();
	return trimmed === "" ? null : trimmed;
}
