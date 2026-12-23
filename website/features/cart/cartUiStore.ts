"use client";

import type { CartAvailableCoupon } from "@/lib/coupons/repo";
import { createLocalPrivateStore } from "@/lib/state/createLocalPrivateStore";

export interface AppliedCoupon {
	templateId: string;
	instanceId?: string;
	title: string;
	kind: CartAvailableCoupon["kind"];

	storeId: string;
}

type SelectionUpdater =
	| Record<string, boolean>
	| ((current: Record<string, boolean>) => Record<string, boolean>);

type CartUiPersistedState = {
	coupon: AppliedCoupon | null;
	selected: Record<string, boolean>;
	selectedAddressId: string | null;
};

type CartUiState = CartUiPersistedState & {
	addressPickerOpen: boolean;
	clearing: boolean;
	couponSheetOpen: boolean;
	clearCoupon: () => void;
	setAddressPickerOpen: (open: boolean) => void;
	setClearing: (clearing: boolean) => void;
	setCoupon: (coupon: AppliedCoupon | null) => void;
	setCouponSheetOpen: (open: boolean) => void;
	setSelected: (selected: SelectionUpdater) => void;
	setSelectedAddressId: (id: string | null) => void;
};

const defaultPersistedState: CartUiPersistedState = {
	coupon: null,
	selected: {},
	selectedAddressId: null,
};

export const useCartUiStore = createLocalPrivateStore<
	CartUiState,
	CartUiPersistedState
>(
	(set) => ({
		...defaultPersistedState,
		addressPickerOpen: false,
		clearing: false,
		couponSheetOpen: false,
		clearCoupon: () => set({ coupon: null }, false, "cart-ui/clearCoupon"),
		setAddressPickerOpen: (addressPickerOpen) =>
			set({ addressPickerOpen }, false, "cart-ui/setAddressPickerOpen"),
		setClearing: (clearing) => set({ clearing }, false, "cart-ui/setClearing"),
		setCoupon: (coupon) => set({ coupon }, false, "cart-ui/setCoupon"),
		setCouponSheetOpen: (couponSheetOpen) =>
			set({ couponSheetOpen }, false, "cart-ui/setCouponSheetOpen"),
		setSelected: (selected) =>
			set(
				(state) => ({
					selected:
						typeof selected === "function"
							? selected(state.selected)
							: selected,
				}),
				false,
				"cart-ui/setSelected",
			),
		setSelectedAddressId: (selectedAddressId) =>
			set({ selectedAddressId }, false, "cart-ui/setSelectedAddressId"),
	}),
	{
		keyName: "cartUi",
		devtoolsName: "cart-ui-store",
		defaults: defaultPersistedState,
		partialize: (state): CartUiPersistedState => ({
			coupon: state.coupon,
			selected: state.selected,
			selectedAddressId: state.selectedAddressId,
		}),
		persistOptions: {
			skipHydration: true,
		},
	},
);
