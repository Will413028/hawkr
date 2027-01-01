/** @vitest-environment jsdom */

import { Code, ConnectError } from "@connectrpc/connect";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const harness = vi.hoisted(() => ({
	useSellerSubscription: vi.fn(),
	toggle: vi.fn(),
	openLoginRequired: vi.fn(),
}));

vi.mock("@/components/shared/AuthGateWaitModal", () => ({
	default: () => null,
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ activeRole: "buyer", status: "signedIn" }),
}));
vi.mock("@/lib/auth/useAuthGate", () => ({
	useAuthGate: () => ({
		authGate: (action: (auth: { activeRole: "buyer" }) => void) =>
			action({ activeRole: "buyer" }),
		authWaiting: false,
	}),
}));
vi.mock("@/lib/hooks/useFollowedSellers", () => ({
	useSetFollowedSeller: () => vi.fn(),
}));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => harness.openLoginRequired,
}));
vi.mock("@/lib/hooks/useSellerSubscription", () => ({
	useSellerSubscription: (...args: unknown[]) => {
		harness.useSellerSubscription(...args);
		return {
			active: false,
			ready: true,
			pending: false,
			toggle: harness.toggle,
		};
	},
}));

import SellerSubscribeButton from "./SellerSubscribeButton";

vi.mock("next-intl", async (importOriginal) =>
	(await import("@/tests/mocks/next-intl-zh-tw")).nextIntlZhTW(importOriginal),
);

afterEach(() => {
	cleanup();
	harness.useSellerSubscription.mockClear();
	harness.toggle.mockReset();
	harness.openLoginRequired.mockReset();
});

async function clickSubscribe() {
	render(
		React.createElement(SellerSubscribeButton, {
			sellerId: "1",
			label: "訂閱",
		}),
	);
	await act(async () => {
		fireEvent.click(screen.getByRole("button"));
	});
}

describe("SellerSubscribeButton follow failure", () => {
	it("leaves an expired session to the app-wide handler, with no notice", async () => {
		harness.toggle.mockRejectedValue(
			new ConnectError("expired", Code.Unauthenticated),
		);
		await clickSubscribe();
		expect(harness.toggle).toHaveBeenCalledTimes(1);
		expect(screen.queryByRole("alert")).toBeNull();
		expect(harness.openLoginRequired).not.toHaveBeenCalled();
	});

	it("shows the notice for any other failure", async () => {
		harness.toggle.mockRejectedValue(
			new ConnectError("down", Code.Unavailable),
		);
		await clickSubscribe();
		expect(screen.getByRole("alert")).toBeTruthy();
	});
});

describe("SellerSubscribeButton follow read", () => {
	it("does not enable the subscription read in previewMode", () => {
		render(
			React.createElement(SellerSubscribeButton, {
				sellerId: "1",
				label: "訂閱",
				previewMode: true,
			}),
		);
		expect(harness.useSellerSubscription).toHaveBeenCalledWith("1", {
			enabled: false,
		});
	});

	it("enables the subscription read outside previewMode", () => {
		render(
			React.createElement(SellerSubscribeButton, {
				sellerId: "1",
				label: "訂閱",
			}),
		);
		expect(harness.useSellerSubscription).toHaveBeenCalledWith("1", {
			enabled: true,
		});
	});
});
