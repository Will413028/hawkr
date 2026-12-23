// @vitest-environment jsdom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("../../api/auth", () => ({
	logout: vi.fn(async () => {}),
	fetchSession: vi.fn(),
	SESSION_UNAVAILABLE: Symbol("session-unavailable"),
	LogoutRevokeFailedError: class extends Error {
		reason = "server";
	},
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({
		push: vi.fn(),
		replace: vi.fn(),
		refresh: vi.fn(),
	}),
}));
vi.mock("@sentry/nextjs", () => ({ captureMessage: vi.fn() }));
vi.mock("@/lib/feedback/toast", () => ({ toast: { error: vi.fn() } }));
vi.mock("@/lib/navigation/document-location", () => ({
	commitDocumentNavigation: vi.fn(),
}));

import { messagesFor } from "@/lib/intl/config";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { ACTIVE_ROLE_STORAGE_KEY } from "../active-role";
import { AuthProvider } from "../context";
import type { SessionState } from "../session-state";
import { useBuyerGate } from "../useBuyerGate";

afterEach(() => {
	cleanup();
	localStorage.clear();
	useAppUiStore.getState().closeOverlay();
});

describe("a buyer action pressed before the session is known", () => {
	it("still asks a stored seller to switch", async () => {
		localStorage.setItem(ACTIVE_ROLE_STORAGE_KEY, "seller");
		const action = vi.fn();
		function Probe() {
			const { buyerGate } = useBuyerGate(vi.fn());
			return React.createElement(
				"button",
				{ type: "button", onClick: () => buyerGate(action) },
				"go",
			);
		}
		let resolve!: (state: SessionState) => void;
		const session = new Promise<SessionState>((done) => {
			resolve = done;
		});
		render(
			React.createElement(
				QueryClientProvider,
				{ client: new QueryClient() },
				React.createElement(NextIntlClientProvider, {
					locale: "zh-TW",
					messages: messagesFor("zh-TW"),
					children: React.createElement(AuthProvider, {
						session,
						children: React.createElement(Probe),
					}),
				}),
			),
		);
		fireEvent.click(screen.getByRole("button", { name: "go" }));
		await act(async () => {
			resolve({
				status: "signedIn",
				identity: { accountId: "7", isSeller: true },
			});
		});

		expect(action).not.toHaveBeenCalled();
		const overlay = useAppUiStore.getState().overlay;
		expect(overlay?.name).toBe("switch-to-buyer");
		await act(async () => {
			if (overlay?.name === "switch-to-buyer") overlay.payload.onConfirm();
		});
		expect(action).toHaveBeenCalledWith(true);
		expect(localStorage.getItem(ACTIVE_ROLE_STORAGE_KEY)).toBe("buyer");
	});
});
