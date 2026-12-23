// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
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

const other = {
	...coupon,
	id: "0198c000-0000-7000-8000-000000000003",
	templateId: "0198c000-0000-7000-8000-000000000003",
	name: "第二張券",
};
const BUYER_CACHE_KEYS = [
	["buyer", "1", "buyer", "available-coupons", {}],
	["buyer", "1", "seller", "coupons", {}],
];

function seededClient(): QueryClient {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	for (const key of BUYER_CACHE_KEYS) client.setQueryData(key, []);
	return client;
}

function show(
	layout: "storefront" | "product" | "account" = "storefront",
	client = seededClient(),
) {
	return render(
		React.createElement(
			QueryClientProvider,
			{ client },
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(ClaimableCoupons, { layout }),
			),
		),
	);
}

beforeEach(() => {
	harness.status = "signedIn";
	harness.activeRole = "buyer";
	harness.list.mockResolvedValue({ items: [coupon], nextPageToken: "" });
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

	it.each(["succeeds", "fails"])(
		"invalidates every buyer query when the claim %s",
		async (outcome) => {
			if (outcome === "fails") {
				harness.claim.mockRejectedValue(
					new ConnectError("sold out", Code.ResourceExhausted),
				);
			}
			const client = seededClient();
			show("storefront", client);
			fireEvent.click(await screen.findByRole("button", { name: "領取" }));
			await waitFor(() => {
				for (const key of BUYER_CACHE_KEYS) {
					expect(client.getQueryState(key)?.isInvalidated).toBe(true);
				}
			});
		},
	);

	it("removes the resume parameter without keeping the router state", async () => {
		window.history.replaceState(
			null,
			"",
			`/sellers/2601234567?claimCoupon=${CAMPAIGN_ID}`,
		);
		window.history.replaceState({ kept: true }, "");
		const replace = vi.spyOn(window.history, "replaceState");
		show();
		await waitFor(() => expect(harness.claim).toHaveBeenCalledTimes(1));
		expect(replace).toHaveBeenCalledWith(null, "", "/sellers/2601234567");
		replace.mockRestore();
	});

	it.each([
		["已存到我的優惠券，結帳時可選用", false],
		["開幕券：", true],
	])("shows %s inside the view-all dialog", async (message, fails) => {
		if (fails) {
			harness.claim.mockRejectedValue(
				new ConnectError("sold out", Code.ResourceExhausted),
			);
		}
		harness.list.mockResolvedValue({
			items: [coupon, other, { ...other, id: "c3", templateId: "c3" }],
			nextPageToken: "",
		});
		show("product");
		fireEvent.click(await screen.findByRole("button", { name: "查看全部" }));
		const dialog = screen.getByRole("dialog");
		fireEvent.click(
			within(dialog).getAllByRole("button", { name: "領取" })[0] as HTMLElement,
		);
		await waitFor(() => expect(dialog.textContent).toContain(message));
	});

	it.each(["storefront", "product"] as const)(
		"offers view-all on the %s block when only another page is left, and loads it",
		async (layout) => {
			harness.list.mockImplementation(
				async ({ pageToken }: { pageToken: string }) =>
					pageToken === "p2"
						? { items: [other], nextPageToken: "" }
						: { items: [coupon], nextPageToken: "p2" },
			);
			show(layout);
			fireEvent.click(await screen.findByRole("button", { name: "查看全部" }));
			const dialog = screen.getByRole("dialog");
			fireEvent.click(within(dialog).getByRole("button", { name: "載入更多" }));
			await within(dialog).findByText("第二張券");
			expect(
				within(
					screen.getByRole("region", { name: "可領取的優惠券", hidden: true }),
				).getAllByText("開幕券").length,
			).toBeGreaterThan(0);
		},
	);

	it("loads the next page on the claimable tab", async () => {
		harness.list.mockImplementation(
			async ({ pageToken }: { pageToken: string }) =>
				pageToken === "p2"
					? { items: [other], nextPageToken: "" }
					: { items: [coupon], nextPageToken: "p2" },
		);
		show("account");
		fireEvent.click(await screen.findByRole("button", { name: "載入更多" }));
		await screen.findByText("第二張券");
		expect(screen.queryByRole("button", { name: "載入更多" })).toBeNull();
	});
});
