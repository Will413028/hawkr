// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	createSellerCoupon: vi.fn(),
	push: vi.fn(),
}));

vi.mock("@hawkr/api/connect/errors", () => ({
	errorText: () => "error",
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/BackLink", () => ({
	BackLink: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", null, children),
}));
vi.mock("@/components/ui", () => ({
	DatePicker: ({
		label,
		value,
		onChange,
		isRequired,
		disabled,
	}: {
		label: string;
		value?: string;
		onChange: (value: string) => void;
		isRequired?: boolean;
		disabled?: boolean;
	}) =>
		React.createElement("input", {
			"aria-label": label,
			type: "date",
			value: value ?? "",
			required: isRequired,
			disabled,
			onChange: (event: React.ChangeEvent<HTMLInputElement>) =>
				onChange(event.currentTarget.value),
		}),
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		type,
		disabled,
		onClick,
	}: {
		children: React.ReactNode;
		type?: "button" | "submit" | "reset";
		disabled?: boolean;
		onClick?: React.MouseEventHandler<HTMLButtonElement>;
	}) =>
		React.createElement(
			"button",
			{ type: type ?? "button", disabled, onClick },
			children,
		),
}));
vi.mock("@/components/ui/Input", () => ({
	Input: ({
		label,
		value,
		onChange,
		type,
		min,
		isRequired,
		disabled,
	}: {
		label: string;
		value?: string;
		onChange?: React.ChangeEventHandler<HTMLInputElement>;
		type?: string;
		min?: number;
		isRequired?: boolean;
		disabled?: boolean;
	}) =>
		React.createElement("input", {
			"aria-label": label,
			value: value ?? "",
			onChange,
			type: type ?? "text",
			min,
			required: isRequired,
			disabled,
		}),
}));
vi.mock("@/lib/hooks/useHydrationSafeClientRender", () => ({
	useHydrationSafeClientRender: () => true,
}));
vi.mock("@/lib/i18n/ui-text", () => ({
	useDefaultErrorText: () => ({}),
	useErrorRefText: () => (ref: { code: string }) => ref.code,
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: mocks.push }),
}));
vi.mock("@/lib/seller/repo", () => ({
	createSellerCoupon: mocks.createSellerCoupon,
	fetchSellerCoupon: vi.fn(),
}));
vi.mock("./CouponBuyerPicker", () => ({ default: () => null }));
vi.mock("./CouponRulesButton", () => ({ default: () => null }));

import { fetchSellerCoupon } from "@/lib/seller/repo";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import CouponFormClient from "./CouponFormClient";

vi.mock("next-intl", async (importOriginal) =>
	(await import("@/tests/mocks/next-intl-zh-tw")).nextIntlZhTW(importOriginal),
);

beforeEach(() => {
	mocks.createSellerCoupon.mockReset();
	mocks.push.mockReset();
});

afterEach(cleanup);

describe("CouponFormClient", () => {
	it("percent campaign without max amount cannot be submitted", async () => {
		const { container } = render(
			React.createElement(CouponFormClient, { mode: "create" }),
			{ wrapper: IntlTestWrapper },
		);

		fireEvent.change(screen.getByRole("textbox"), {
			target: { value: "Percent campaign" },
		});
		const percentType = container.querySelector<HTMLInputElement>(
			'input[name="coupon-type"][value="percent"]',
		);
		if (!percentType) throw new Error("percent type option missing");
		fireEvent.click(percentType);
		const dates =
			container.querySelectorAll<HTMLInputElement>('input[type="date"]');
		fireEvent.change(dates[0], { target: { value: "2026-01-01" } });
		fireEvent.change(dates[1], { target: { value: "2026-01-02" } });

		const maxAmount = Array.from(
			container.querySelectorAll<HTMLInputElement>('input[type="number"]'),
		).find(
			(input) => input.required && input.min === "1" && input.value === "",
		);
		expect(maxAmount).toBeDefined();
		fireEvent.submit(container.querySelector("form") as HTMLFormElement);

		expect(await screen.findByRole("alert")).toBeTruthy();
		expect(mocks.createSellerCoupon).not.toHaveBeenCalled();
	});

	it("shows buyer names, and says why when there is none, without any ID", async () => {
		vi.mocked(fetchSellerCoupon).mockResolvedValue({
			id: "c-1",
			name: "指定券",
			type: "amount",
			value: 50,
			targetType: "specific",
			buyerAccountIds: ["buyer-named", "buyer-unnamed"],
			targetAccounts: [
				{ buyerId: "buyer-named", nickname: "王小明" },
				{ buyerId: "buyer-unnamed" },
			],
		});
		const { container } = render(
			React.createElement(CouponFormClient, {
				mode: "edit",
				couponId: "c-1",
			}),
			{ wrapper: IntlTestWrapper },
		);

		expect(await screen.findByText("王小明")).toBeTruthy();
		expect(screen.getByText("未設定顯示名稱的買家")).toBeTruthy();
		expect(container.textContent).not.toContain("buyer-");
	});

	it("does not print the ID of a preset buyer whose name is unknown", () => {
		const { container } = render(
			React.createElement(CouponFormClient, {
				mode: "create",
				presetBuyer: { id: "buyer-preset" },
			}),
			{ wrapper: IntlTestWrapper },
		);

		expect(screen.getByText("讀不到買家名稱")).toBeTruthy();
		expect(container.textContent).not.toContain("buyer-preset");
	});
});
