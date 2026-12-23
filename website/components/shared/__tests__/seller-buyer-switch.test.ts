// @vitest-environment jsdom

import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const harness = vi.hoisted(() => ({
	pathname: "/seller-center/dashboard",
	outsideAuth: false,
	order: [] as string[],
	switchRole: vi.fn((_role: string) => true),
	commit: vi.fn(),
}));

vi.mock("@/lib/intl/navigation", () => ({
	usePathname: () => harness.pathname,
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => {
		if (harness.outsideAuth) throw new Error("useAuth outside AuthProvider");
		return { switchRole: harness.switchRole };
	},
}));
vi.mock("@/lib/navigation/document-location", () => ({
	commitDocumentNavigation: harness.commit,
}));

import AppOverlayHost from "@/components/shared/AppOverlayHost";
import SwitchToBuyerDialog from "@/components/shared/auth/SwitchToBuyerDialog";
import GoShoppingMenuButton from "@/components/shared/GoShoppingMenuButton";
import { useAppUiStore } from "@/lib/state/app-ui-store";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

function show(element: React.ReactElement) {
	return render(React.createElement(IntlTestWrapper, null, element));
}

beforeEach(() => {
	harness.pathname = "/seller-center/dashboard";
	harness.order = [];
	harness.outsideAuth = false;
	harness.switchRole.mockReset();
	harness.switchRole.mockImplementation((role) => {
		harness.order.push(`switch:${role}`);
		return true;
	});
	harness.commit.mockReset();
});

afterEach(cleanup);

describe("seller switching to buyer", () => {
	it("switches the role and goes to the market home", () => {
		show(
			React.createElement(GoShoppingMenuButton, {
				menuItemProps: { role: "menuitem" },
			}),
		);
		fireEvent.click(screen.getByRole("menuitem", { name: "前往賣場購物" }));
		expect(harness.switchRole).toHaveBeenCalledWith("buyer");
		expect(harness.commit).toHaveBeenCalledWith("/");
	});

	it("has no entry while acting for a seller", () => {
		harness.pathname = "/adm/session-1/orders";
		show(
			React.createElement(GoShoppingMenuButton, {
				menuItemProps: { role: "menuitem" },
			}),
		);
		expect(screen.queryByText("前往賣場購物")).toBeNull();
	});

	it("closes the dialog and confirms", () => {
		const onClose = vi.fn();
		show(
			React.createElement(SwitchToBuyerDialog, {
				onClose,
				onConfirm: () => harness.order.push("continue"),
			}),
		);
		fireEvent.click(screen.getByRole("button", { name: "切換並繼續" }));
		expect(harness.order).toEqual(["continue"]);
		expect(onClose).toHaveBeenCalledTimes(1);
	});

	it("leaves the action undone when cancelled", () => {
		const onConfirm = vi.fn();
		show(
			React.createElement(SwitchToBuyerDialog, {
				onClose: vi.fn(),
				onConfirm,
			}),
		);
		fireEvent.click(screen.getByRole("button", { name: "取消" }));
		expect(onConfirm).not.toHaveBeenCalled();
	});

	it("shows the prompt from the overlay host, which sits outside AuthProvider", () => {
		harness.pathname = "/sellers/2601234567";
		harness.outsideAuth = true;
		const onConfirm = vi.fn();
		show(React.createElement(AppOverlayHost));
		act(() => useAppUiStore.getState().openSwitchToBuyer(onConfirm));
		fireEvent.click(screen.getByRole("button", { name: "切換並繼續" }));
		expect(onConfirm).toHaveBeenCalledTimes(1);
	});
});
