// @vitest-environment jsdom

import { cleanup, render as renderWithoutIntl } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	pathname: "/",
	replace: vi.fn(),
}));

vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	usePathname: () => mocks.pathname,
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({
		activeRole: "seller",
		status: "signedIn",
	}),
}));
vi.mock("@/lib/auth/storage", () => ({ getActiveRole: () => "seller" }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ replace: mocks.replace }),
}));

import SellerWorkspaceLock from "@/components/shared/SellerWorkspaceLock";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const render = (
	ui: React.ReactElement,
	options?: Parameters<typeof renderWithoutIntl>[1],
) => renderWithoutIntl(ui, { ...options, wrapper: IntlTestWrapper });

function visit(pathname: string) {
	mocks.pathname = pathname;
	render(React.createElement(SellerWorkspaceLock));
}

describe("SellerWorkspaceLock", () => {
	beforeEach(() => mocks.replace.mockReset());
	afterEach(cleanup);

	it.each([
		"/",
		"/market/products",
		"/products/p1",
		"/sellers/2601234567",
		"/account/orders",
		"/checkout",
		"/seller/measures",
	])("seller 視角進 %s 不會被導回工作區", (pathname) => {
		visit(pathname);
		expect(mocks.replace).not.toHaveBeenCalled();
	});

	it.each(["/cart", "/orders/A1", "/payment/return"])(
		"seller 視角進沒有 ZoneGate 的買家頁 %s 仍被導回工作區",
		(pathname) => {
			visit(pathname);
			expect(mocks.replace).toHaveBeenCalledWith("/seller-center/dashboard");
		},
	);
});
