export const CURRENCY = "TWD";

export type AnalyticsRole = "buyer" | "seller";

export interface GA4Item {
	item_id: string;
	item_name: string;
	price?: number;
	quantity?: number;

	item_brand?: string;

	affiliation?: string;

	item_variant?: string;
	item_category?: string;
	item_category2?: string;
	item_category3?: string;
	index?: number;
	discount?: number;
	coupon?: string;
	item_list_id?: string;
	item_list_name?: string;
}

export type GA4EventParams = Record<string, unknown>;
