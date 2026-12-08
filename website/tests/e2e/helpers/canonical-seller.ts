import type { APIRequestContext } from "@playwright/test";

const ATTEMPTS = 3;
const URL =
	"/api/connect/hawkr.seller.v1alpha1.SellerPublicService/BatchGetStores";

const RETRYABLE = (status: number) => status >= 500 || status === 429;

export async function canonicalSellerSegment(
	request: APIRequestContext,
	storeId: string,
): Promise<string | null> {
	let lastFailure = "request was not attempted";

	for (let attempt = 1; attempt <= ATTEMPTS; attempt++) {
		try {
			const response = await request.post(URL, {
				data: { ids: [storeId] },
				headers: { "Connect-Protocol-Version": "1" },
				failOnStatusCode: false,
				timeout: 15_000,
			});
			const status = response.status();
			if (status !== 200) {
				lastFailure = `${status} ${URL}`;
				if (!RETRYABLE(status)) break;
				continue;
			}
			const body = (await response.json()) as {
				stores?: { id?: unknown; storeCode?: unknown }[];
			};
			const card = body.stores?.find((s) => String(s.id) === storeId);
			const storeCode = String(card?.storeCode ?? "").trim();
			return /^\d+$/.test(storeCode) ? storeCode : null;
		} catch (error) {
			lastFailure = error instanceof Error ? error.message : String(error);
		}
	}

	throw new Error(
		`could not resolve the store_code of store ${storeId} after ` +
			`${ATTEMPTS} attempts: ${lastFailure}. NOT falling back to the store_id: ` +
			`the storefront is keyed by store_code and would answer 404.`,
	);
}
