// @vitest-environment jsdom

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	pathname: "/",
	auth: { status: "signedIn", activeRole: "buyer", hasSeller: false },
}));

vi.mock("@/lib/intl/navigation", () => ({
	usePathname: () => mocks.pathname,
}));
vi.mock("@/lib/auth/context", () => ({ useAuth: () => mocks.auth }));
vi.mock("@/components/shared/Footer", () => ({
	default: () => React.createElement("footer", null, "buyer footer"),
}));
vi.mock("@/components/shared/SellerFooter", () => ({
	default: () => React.createElement("footer", null, "seller footer"),
}));
vi.mock("@/components/shared/SiteBackgroundToggle", () => ({
	default: () => null,
}));

import RoleAwareFooter from "@/components/shared/RoleAwareFooter";

function show(pathname: string, hasSeller: boolean, status = "signedIn") {
	mocks.pathname = pathname;
	mocks.auth = { status, activeRole: "buyer", hasSeller };
	render(React.createElement(RoleAwareFooter, { categoryColumns: null }));
}

afterEach(cleanup);

describe("收入頁的頁尾", () => {
	it("沒有營業中店的帳號用買家頁尾", () => {
		show("/seller-center/earnings", false);
		expect(screen.getByText("buyer footer")).toBeTruthy();
	});

	it("登入狀態讀取失敗時維持賣家頁尾", () => {
		show("/seller-center/earnings", false, "unavailable");
		expect(screen.getByText("seller footer")).toBeTruthy();
	});

	it("賣家，以及賣家中心其他頁，用賣家頁尾", () => {
		show("/seller-center/earnings", true);
		expect(screen.getByText("seller footer")).toBeTruthy();
		cleanup();
		show("/seller-center/orders", false);
		expect(screen.getByText("seller footer")).toBeTruthy();
	});
});
