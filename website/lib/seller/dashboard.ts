import type { Date as ProtoDate } from "@hawkr/api/gen/google/type/date_pb";
import type {
	Dashboard,
	DashboardPeriod,
	PeriodAmount,
	PeriodCount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "@/lib/connect/seller";

export type SellerDashboard = Dashboard;

type SellerClient = ReturnType<typeof sellerAppClient>;

export async function fetchSellerDashboard(
	client: () => SellerClient = sellerAppClient,
): Promise<SellerDashboard> {
	const res = await client().getMyDashboard({});
	if (!res.dashboard)
		throw new Error("GetMyDashboard response has no dashboard");
	return res.dashboard;
}

export function periodGrowthPercent(
	pair: PeriodAmount | PeriodCount | undefined,
): number | undefined {
	if (!pair) return undefined;
	const current = Number(pair.current);
	const previous = Number(pair.previous);
	if (!Number.isFinite(current) || !Number.isFinite(previous)) return undefined;
	if (previous === 0) return undefined;
	return Math.round(((current - previous) / previous) * 100);
}

function monthDay(date: ProtoDate | undefined): string | undefined {
	if (!date || date.month === 0 || date.day === 0) return undefined;
	return `${date.month}/${date.day}`;
}

export function periodLabel(
	period: DashboardPeriod | undefined,
): string | undefined {
	const first = monthDay(period?.firstDate);
	const last = monthDay(period?.lastDate);
	if (!first || !last) return undefined;
	return `${first}–${last}`;
}
