import { Code, ConnectError } from "@connectrpc/connect";
import { EmbeddedOnboardingRuntime } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	type GetMyEarningsBalancesResponse,
	type GetMyEarningsSummaryResponse,
	type ListMyEarningsEntriesResponse,
	type ListMyPayoutTransfersResponse,
	type PayoutStore,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerAppClient } from "../connect/seller";

type SellerClient = ReturnType<typeof sellerAppClient>;

const EARNINGS_PAGE_SIZE = 20;

export async function fetchPayoutStores(
	client: () => SellerClient = sellerAppClient,
): Promise<PayoutStore[]> {
	const res = await client().getMyPayoutStores({});
	return res.stores;
}

export function selectPayoutStore(
	stores: readonly PayoutStore[],
	requested: string | null,
): PayoutStore | undefined {
	return (
		stores.find((store) => store.storeId === requested) ??
		stores.find((store) => store.status !== StoreStatus.CLOSED) ??
		stores[0]
	);
}

export function hasOperatingStore(stores: readonly PayoutStore[]): boolean {
	return stores.some((store) => store.status === StoreStatus.ACTIVE);
}

export function fetchEarningsBalances(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<GetMyEarningsBalancesResponse> {
	return client().getMyEarningsBalances({ storeId });
}

export function fetchEarningsSummary(
	storeId: string,
	year: number,
	month: number,
	client: () => SellerClient = sellerAppClient,
): Promise<GetMyEarningsSummaryResponse> {
	return client().getMyEarningsSummary({ storeId, year, month });
}

export function fetchEarningsEntries(
	storeId: string,
	pageToken: string,
	client: () => SellerClient = sellerAppClient,
): Promise<ListMyEarningsEntriesResponse> {
	return client().listMyEarningsEntries({
		storeId,
		pageSize: EARNINGS_PAGE_SIZE,
		pageToken,
	});
}

export function fetchPayoutTransfers(
	storeId: string,
	pageToken: string,
	client: () => SellerClient = sellerAppClient,
): Promise<ListMyPayoutTransfersResponse> {
	return client().listMyPayoutTransfers({
		storeId,
		pageSize: EARNINGS_PAGE_SIZE,
		pageToken,
	});
}

export type PayoutView =
	| { kind: "unavailable" }
	| { kind: "embedded"; clientSecret: string; publishableKey: string };

export async function createPayoutView(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<PayoutView> {
	try {
		const res = await client().createPayoutViewSession({
			storeId,
			embeddedRuntimes: [EmbeddedOnboardingRuntime.STRIPE_CONNECT_JS],
		});
		if (res.provider.case !== "stripe") {
			throw new Error("unknown payout provider");
		}
		const { clientSecret, publishableKey } = res.provider.value;
		if (!clientSecret || !publishableKey) {
			throw new Error("payout session is incomplete");
		}
		return { kind: "embedded", clientSecret, publishableKey };
	} catch (error) {
		const code = ConnectError.from(error).code;
		if (code === Code.NotFound || code === Code.FailedPrecondition) {
			return { kind: "unavailable" };
		}
		throw error;
	}
}
