// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const harness = vi.hoisted(() => ({
	pathname: "/seller-center/dashboard",
	order: [] as string[],
	switchRole: vi.fn((_role: string) => true),
	commit: vi.fn(),
}));

vi.mock("@/lib/intl/navigation", () => ({
	usePathname: () => harness.pathname,
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ switchRole: harness.switchRole }),
}));
vi.mock("@/lib/navigation/document-location", () => ({
	commitDocumentNavigation: harness.commit,
}));

import SwitchToBuyerDialog from "@/components/shared/auth/SwitchToBuyerDialog";
import GoShoppingMenuButton from "@/components/shared/GoShoppingMenuButton";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

function show(element: React.ReactElement) {
	return render(React.createElement(IntlTestWrapper, null, element));
}

beforeEach(() => {
	harness.pathname = "/seller-center/dashboard";
	harness.order = [];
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

	it("continues the action after the switch", () => {
		const onClose = vi.fn();
		show(
			React.createElement(SwitchToBuyerDialog, {
				onClose,
				onConfirm: () => harness.order.push("continue"),
			}),
		);
		fireEvent.click(screen.getByRole("button", { name: "切換並繼續" }));
		expect(harness.order).toEqual(["switch:buyer", "continue"]);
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
		expect(harness.switchRole).not.toHaveBeenCalled();
		expect(onConfirm).not.toHaveBeenCalled();
	});
});
