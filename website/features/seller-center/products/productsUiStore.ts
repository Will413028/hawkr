"use client";

import { createLocalPrivateStore } from "@/lib/state/createLocalPrivateStore";

export type ProductStatusView =
	| "draft"
	| "active"
	| "archived"
	| "low_stock"
	| undefined;

type SellerProductsPersistedState = {
	search: string;
	statusFilter: ProductStatusView;
};

type SellerProductsUiState = SellerProductsPersistedState & {
	setSearch: (search: string) => void;
	setStatusFilter: (filter: ProductStatusView) => void;
};

function migrateProductFilter(value: unknown): ProductStatusView {
	if (value === 1 || value === "1" || value === "4004" || value === "active")
		return "active";
	if (value === 0 || value === "0" || value === "4001" || value === "draft")
		return "draft";
	if (value === 2 || value === "2" || value === "4003" || value === "archived")
		return "archived";
	if (value === "low_stock") return "low_stock";
	return undefined;
}

const defaultState: SellerProductsPersistedState = {
	search: "",
	statusFilter: undefined,
};

export const useSellerProductsUiStore = createLocalPrivateStore<
	SellerProductsUiState,
	SellerProductsPersistedState
>(
	(set) => ({
		...defaultState,
		setSearch: (search) => set({ search }, false, "seller-products/setSearch"),
		setStatusFilter: (statusFilter) =>
			set({ statusFilter }, false, "seller-products/setStatusFilter"),
	}),
	{
		keyName: "sellerProductsUi",
		devtoolsName: "seller-products-ui-store",
		defaults: defaultState,
		partialize: (state): SellerProductsPersistedState => ({
			search: state.search,
			statusFilter: state.statusFilter,
		}),
		persistOptions: {
			version: 2,
			migrate: (persisted): SellerProductsPersistedState => {
				const state =
					persisted && typeof persisted === "object"
						? (persisted as Partial<SellerProductsPersistedState>)
						: {};
				return {
					search: typeof state.search === "string" ? state.search : "",
					statusFilter: migrateProductFilter(state.statusFilter),
				};
			},
		},
	},
);
