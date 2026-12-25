// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { PaymentAccountStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	ClosedStorePayoutSchema,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	cleanup,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import ClosedStorePayoutsPage from "./ClosedStorePayoutsPage";
import PayoutsAccountEntry from "./PayoutsAccountEntry";

const state = vi.hoisted(() => ({
	stores: [] as unknown[],
	error: null as Error | null,
	refreshed: [] as (string | undefined)[],
	search: "",
}));
const router = vi.hoisted(() => ({ replace: vi.fn() }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => router,
}));
vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	useSearchParams: () => new URLSearchParams(state.search),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useClosedStorePayouts: () => ({
		stores: state.error ? null : state.stores,
		loading: false,
		error: state.error,
		refetch: vi.fn(),
	}),
	useMyPaymentAccount: () => ({
		account: null,
		loading: false,
		error: null,
		refetch: vi.fn(),
	}),
	useMyStoreId: () => undefined,
	useRefreshPaymentAccount: (storeId?: string) => async () => {
		state.refreshed.push(storeId);
	},
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: React.ReactNode }) =>
		React.createElement("a", { href }, children),
}));

const NOTICE = "還有款項尚未撥出，請確認收款帳戶可以收款。";

function owed(
	storeId: string,
	storeName: string,
	taskState = OnboardingTaskState.ACTION_REQUIRED,
) {
	return create(ClosedStorePayoutSchema, {
		storeId,
		storeName,
		paymentAccount: { status: PaymentAccountStatus.ACTION_REQUIRED },
		paymentTask: {
			id: OnboardingTaskId.PAYMENT_ACCOUNT,
			state: taskState,
			action: OnboardingAction.START_PAYMENT_ONBOARDING,
		},
	});
}

function show(component: React.ComponentType) {
	return render(React.createElement(component), {
		wrapper: IntlTestWrapper,
	});
}

afterEach(() => {
	cleanup();
	state.stores = [];
	state.error = null;
	state.refreshed = [];
	state.search = "";
	router.replace.mockReset();
});

describe("PayoutsAccountEntry", () => {
	it("清單不為空才出現，連到款項頁", () => {
		state.stores = [owed("11", "舊店一")];
		show(PayoutsAccountEntry);
		expect(
			screen.getByRole("link", { name: /查看收入/ }).getAttribute("href"),
		).toBe("/seller/payouts");
	});

	it("清單為空不出現", () => {
		const { container } = show(PayoutsAccountEntry);
		expect(container.textContent).toBe("");
	});
});

describe("ClosedStorePayoutsPage", () => {
	it("每間舊店各自以店名顯示收款帳戶", () => {
		state.stores = [owed("11", "舊店一"), owed("12", "舊店二")];
		show(ClosedStorePayoutsPage);
		expect(screen.getByRole("heading", { name: "商店已關閉" })).toBeTruthy();
		expect(screen.getByText(NOTICE)).toBeTruthy();
		for (const name of ["舊店一", "舊店二"]) {
			const region = screen.getByRole("region", { name });
			expect(
				within(region).getByRole("button", { name: "前往設定收款帳戶" }),
			).toBeTruthy();
		}
		expect(router.replace).not.toHaveBeenCalled();
	});

	it("從開通頁返回時只確認網址指定的那一間", async () => {
		state.stores = [
			owed("11", "舊店一", OnboardingTaskState.COMPLETED),
			owed("12", "舊店二"),
		];
		state.search = "payment=return&store=12";
		show(ClosedStorePayoutsPage);
		await waitFor(() => expect(state.refreshed).toContain("12"));
		expect(state.refreshed).toEqual(["12"]);
	});

	it("清單為空：不顯示款項提示，回帳號首頁", () => {
		show(ClosedStorePayoutsPage);
		expect(screen.queryByText(NOTICE)).toBeNull();
		expect(router.replace).toHaveBeenCalledWith("/account");
	});

	it("讀取失敗留在原頁", () => {
		state.error = new ConnectError("boom", Code.Internal);
		show(ClosedStorePayoutsPage);
		expect(screen.getByRole("alert")).toBeTruthy();
		expect(router.replace).not.toHaveBeenCalled();
	});
});
