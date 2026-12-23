// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const harness = vi.hoisted(() => ({
	status: "signedIn" as "signedIn" | "guest" | "unknown",
	activeRole: "buyer" as "buyer" | "seller" | null,
	switchRole: vi.fn((_role: string) => true),
	claim: vi.fn(),
	list: vi.fn(),
}));

vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({
		status: harness.status,
		activeRole: harness.activeRole,
		switchRole: harness.switchRole,
	}),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "1" }),
}));
vi.mock("@/lib/coupons/repo", () => ({
	claimCouponVoucher: harness.claim,
	fetchClaimableCampaigns: harness.list,
}));
vi.mock("@/components/shared/AuthGateWaitModal", () => ({
	default: () => null,
}));

import { useAppUiStore } from "@/lib/state/app-ui-store";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import ClaimableCoupons from "./ClaimableCoupons";

const CAMPAIGN_ID = "0198c000-0000-7000-8000-000000000001";
const coupon = {
	id: CAMPAIGN_ID,
	templateId: CAMPAIGN_ID,
	name: "開幕券",
	type: "amount",
	kind: "cash",
	value: 50,
};

function show() {
	return render(
		React.createElement(
			QueryClientProvider,
			{
				client: new QueryClient({
					defaultOptions: { queries: { retry: false } },
				}),
			},
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(ClaimableCoupons, { layout: "storefront" }),
			),
		),
	);
}

beforeEach(() => {
	harness.status = "signedIn";
	harness.activeRole = "buyer";
	harness.list.mockResolvedValue([coupon]);
	harness.claim.mockResolvedValue(undefined);
	window.history.replaceState(null, "", "/sellers/2601234567");
});

afterEach(() => {
	cleanup();
	useAppUiStore.getState().closeOverlay();
	harness.claim.mockReset();
	harness.list.mockReset();
	harness.switchRole.mockClear();
});

describe("ClaimableCoupons", () => {
	it("claims a coupon and keeps it on screen as claimed", async () => {
		show();
		fireEvent.click(await screen.findByRole("button", { name: "領取" }));
		await screen.findByText("已存到我的優惠券，結帳時可選用");
		expect(harness.claim).toHaveBeenCalledWith(CAMPAIGN_ID);
		expect(
			screen.getByRole("button", { name: "已領取" }).hasAttribute("disabled"),
		).toBe(true);
	});

	it("shows why a fully claimed coupon was refused and reads the list again", async () => {
		harness.claim.mockRejectedValue(
			new ConnectError("sold out", Code.ResourceExhausted),
		);
		show();
		fireEvent.click(await screen.findByRole("button", { name: "領取" }));
		expect((await screen.findByRole("alert")).textContent).toContain(
			"開幕券：",
		);
		await waitFor(() => expect(harness.list).toHaveBeenCalledTimes(2));
		expect(screen.queryByText("已存到我的優惠券，結帳時可選用")).toBeNull();
	});

	it("sends a guest to login with the campaign in the return address", async () => {
		harness.status = "guest";
		harness.activeRole = null;
		show();
		fireEvent.click(await screen.findByRole("button", { name: "領取" }));
		const overlay = useAppUiStore.getState().overlay;
		expect(overlay?.name).toBe("login-required");
		expect(
			overlay?.name === "login-required" ? overlay.payload?.redirect : "",
		).toBe(`/sellers/2601234567?claimCoupon=${CAMPAIGN_ID}`);
		expect(harness.claim).not.toHaveBeenCalled();
	});

	it("resumes the claim once after login and drops the parameter", async () => {
		window.history.replaceState(
			null,
			"",
			`/sellers/2601234567?claimCoupon=${CAMPAIGN_ID}`,
		);
		const first = show();
		await waitFor(() => expect(harness.claim).toHaveBeenCalledTimes(1));
		expect(window.location.search).toBe("");
		first.unmount();
		show();
		await screen.findByRole("button", { name: "領取" });
		expect(harness.claim).toHaveBeenCalledTimes(1);
	});

	it("ignores a campaign id that is not a UUID", async () => {
		window.history.replaceState(
			null,
			"",
			"/sellers/2601234567?claimCoupon=../admin",
		);
		show();
		await screen.findByRole("button", { name: "領取" });
		expect(window.location.search).toBe("");
		expect(harness.claim).not.toHaveBeenCalled();
	});

	it("asks a seller to switch and claims after the switch is confirmed", async () => {
		harness.activeRole = "seller";
		show();
		fireEvent.click(await screen.findByRole("button", { name: "領取" }));
		expect(harness.claim).not.toHaveBeenCalled();
		const overlay = useAppUiStore.getState().overlay;
		expect(overlay?.name).toBe("switch-to-buyer");
		if (overlay?.name === "switch-to-buyer") overlay.payload.onConfirm();
		await waitFor(() =>
			expect(harness.claim).toHaveBeenCalledWith(CAMPAIGN_ID),
		);
	});
});
