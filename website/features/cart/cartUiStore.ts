"use client";

import type { CartAvailableCoupon } from "@/lib/coupons/repo";
import { createLocalPrivateStore } from "@/lib/state/createLocalPrivateStore";

export interface AppliedCoupon {
	templateId: string;
	instanceId?: string;
	title: string;
	kind: CartAvailableCoupon["kind"];
	estimatedDiscount: number;
	/** 券適用賣家的 store surrogate（來自 `applicableStoreId`；空 = 全平台券）。 */
	storeId: string;
}

type SelectionUpdater =
	| Record<string, boolean>
	| ((current: Record<string, boolean>) => Record<string, boolean>);

type CartUiPersistedState = {
	coupon: AppliedCoupon | null;
	note: string;
	selected: Record<string, boolean>;
	selectedAddressId: string | null;
};

type CartUiState = CartUiPersistedState & {
	addressPickerOpen: boolean;
	clearing: boolean;
	couponSheetOpen: boolean;
	lastValidateAt: number;
	validationRefreshNonce: number;
	clearCoupon: () => void;
	requestValidationRefresh: () => void;
	setAddressPickerOpen: (open: boolean) => void;
	setClearing: (clearing: boolean) => void;
	setCoupon: (coupon: AppliedCoupon | null) => void;
	setCouponSheetOpen: (open: boolean) => void;
	setLastValidateAt: (timestamp: number) => void;
	setNote: (note: string) => void;
	setSelected: (selected: SelectionUpdater) => void;
	setSelectedAddressId: (id: string | null) => void;
};

const defaultPersistedState: CartUiPersistedState = {
	coupon: null,
	note: "",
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
		lastValidateAt: 0,
		validationRefreshNonce: 0,
		clearCoupon: () => set({ coupon: null }, false, "cart-ui/clearCoupon"),
		requestValidationRefresh: () =>
			set(
				(state) => ({
					validationRefreshNonce: state.validationRefreshNonce + 1,
				}),
				false,
				"cart-ui/requestValidationRefresh",
			),
		setAddressPickerOpen: (addressPickerOpen) =>
			set({ addressPickerOpen }, false, "cart-ui/setAddressPickerOpen"),
		setClearing: (clearing) => set({ clearing }, false, "cart-ui/setClearing"),
		setCoupon: (coupon) => set({ coupon }, false, "cart-ui/setCoupon"),
		setCouponSheetOpen: (couponSheetOpen) =>
			set({ couponSheetOpen }, false, "cart-ui/setCouponSheetOpen"),
		setLastValidateAt: (lastValidateAt) =>
			set({ lastValidateAt }, false, "cart-ui/setLastValidateAt"),
		setNote: (note) => set({ note }, false, "cart-ui/setNote"),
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
			note: state.note,
			selected: state.selected,
			selectedAddressId: state.selectedAddressId,
		}),
		persistOptions: {
			skipHydration: true,
		},
	},
);
