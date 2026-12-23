"use client";

import { create } from "zustand";
import { devtools } from "zustand/middleware";

export interface LoginRequiredOverlayPayload {
	redirect?: string;
	title?: string;
	description?: string;
	actionLabel?: string;
}

export interface SwitchToBuyerOverlayPayload {
	onConfirm: () => void;
}

type AppOverlay =
	| { name: "login-required"; payload?: LoginRequiredOverlayPayload }
	| { name: "switch-to-buyer"; payload: SwitchToBuyerOverlayPayload }
	| null;

type AppUiState = {
	overlay: AppOverlay;
	openLoginRequired: (payload?: LoginRequiredOverlayPayload) => void;
	openSwitchToBuyer: (onConfirm: () => void) => void;
	closeOverlay: () => void;
};

export const useAppUiStore = create<AppUiState>()(
	devtools(
		(set) => ({
			overlay: null,
			openLoginRequired: (payload) =>
				set(
					{ overlay: { name: "login-required", payload } },
					false,
					"app-ui/openLoginRequired",
				),
			openSwitchToBuyer: (onConfirm) =>
				set(
					{ overlay: { name: "switch-to-buyer", payload: { onConfirm } } },
					false,
					"app-ui/openSwitchToBuyer",
				),
			closeOverlay: () => set({ overlay: null }, false, "app-ui/closeOverlay"),
		}),
		{
			name: "app-ui-store",
			enabled: process.env.NODE_ENV === "development",
		},
	),
);
