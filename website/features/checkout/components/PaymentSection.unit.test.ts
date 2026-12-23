// @vitest-environment jsdom

import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { messagesFor } from "@/lib/intl/config";
import { twd } from "@/tests/helpers/money";

const mocks = vi.hoisted(() => ({ loadStripe: vi.fn() }));

vi.mock("@stripe/stripe-js", () => ({ loadStripe: mocks.loadStripe }));
vi.mock("@stripe/react-stripe-js", () => ({
	Elements: ({ children }: { children: React.ReactNode }) => children,
	PaymentElement: () => "payment-fields",
	useStripe: () => null,
	useElements: () => null,
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		onClick,
	}: {
		children?: React.ReactNode;
		onClick?: () => void;
	}) => React.createElement("button", { type: "button", onClick }, children),
}));

import PaymentSection from "./PaymentSection";

afterEach(cleanup);

describe("payment fields", () => {
	it("says the script failed and loads it again on retry", async () => {
		mocks.loadStripe.mockRejectedValueOnce(new Error("blocked"));
		mocks.loadStripe.mockResolvedValue({});
		render(
			React.createElement(NextIntlClientProvider, {
				locale: "zh-TW",
				messages: messagesFor("zh-TW"),
				children: React.createElement(PaymentSection, {
					amount: twd(100),
					publishableKey: "pk_test",
					onHandle: () => {},
				}),
			}),
		);
		await screen.findByText("目前無法載入付款方式，請稍後再試。");
		expect(screen.queryByText("payment-fields")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "重試" }));
		await screen.findByText("payment-fields");
		await waitFor(() => expect(mocks.loadStripe).toHaveBeenCalledTimes(2));
	});
});
