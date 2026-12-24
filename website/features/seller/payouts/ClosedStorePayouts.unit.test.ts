// @vitest-environment jsdom

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { PaymentAccountStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	GetMyOnboardingResponseSchema,
	GetMyStoreResponseSchema,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskState,
	PaymentAccountSchema,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import ClosedStorePayoutsPage from "./ClosedStorePayoutsPage";
import PayoutsAccountEntry from "./PayoutsAccountEntry";

const state = vi.hoisted(() => ({
	store: null as unknown,
	error: null as Error | null,
	onboarding: null as unknown,
	account: null as unknown,
	options: [] as unknown[],
}));
const router = vi.hoisted(() => ({ replace: vi.fn() }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => router,
}));
vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useClosedStore: () => ({
		data: state.store,
		loading: false,
		error: state.error,
	}),
	useMyOnboarding: (options: unknown) => {
		state.options.push(options);
		return {
			onboarding: state.onboarding,
			loading: false,
			error: null,
			refetch: vi.fn(),
		};
	},
	useMyPaymentAccount: (options: unknown) => {
		state.options.push(options);
		return {
			account: state.account,
			loading: false,
			error: null,
			refetch: vi.fn(),
		};
	},
	useRefreshPaymentAccount: () => async () => {},
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: React.ReactNode }) =>
		React.createElement("a", { href }, children),
}));

const NOTICE = "還有款項尚未撥出，請確認收款帳戶可以收款。";

function myStore(
	init: MessageInitShape<typeof GetMyStoreResponseSchema>,
): void {
	state.store = create(GetMyStoreResponseSchema, init);
}

function closedAndOwed(): void {
	myStore({
		store: { status: StoreStatus.CLOSED },
		closing: { hasUnsettledPayouts: true },
	});
	state.onboarding = create(GetMyOnboardingResponseSchema, {
		tasks: [
			{
				id: OnboardingTaskId.PAYMENT_ACCOUNT,
				state: OnboardingTaskState.ACTION_REQUIRED,
				action: OnboardingAction.START_PAYMENT_ONBOARDING,
			},
		],
	});
	state.account = create(PaymentAccountSchema, {
		status: PaymentAccountStatus.ACTION_REQUIRED,
	});
}

function show(component: React.ComponentType) {
	return render(React.createElement(component), {
		wrapper: IntlTestWrapper,
	});
}

afterEach(() => {
	cleanup();
	state.store = null;
	state.error = null;
	state.onboarding = null;
	state.account = null;
	state.options = [];
	router.replace.mockReset();
});

describe("PayoutsAccountEntry", () => {
	it("已關閉且有未撥款項才出現，連到款項頁", () => {
		closedAndOwed();
		show(PayoutsAccountEntry);
		expect(
			screen.getByRole("link", { name: /查看收入/ }).getAttribute("href"),
		).toBe("/seller/payouts");
	});

	it.each([
		["營業中", { store: { status: StoreStatus.ACTIVE } }],
		[
			"關閉中",
			{
				store: { status: StoreStatus.CLOSING },
				closing: { hasUnsettledPayouts: true },
			},
		],
		["已了結", { store: { status: StoreStatus.CLOSED } }],
	])("%s 不出現", (_name, init) => {
		myStore(init);
		const { container } = show(PayoutsAccountEntry);
		expect(container.textContent).toBe("");
	});

	it("沒有店的買家看不到入口也看不到錯誤", () => {
		state.error = new ConnectError("none", Code.NotFound);
		const { container } = show(PayoutsAccountEntry);
		expect(container.textContent).toBe("");
	});
});

describe("ClosedStorePayoutsPage", () => {
	it("沒有賣家角色也讀得到收款帳戶並可繼續開通", () => {
		closedAndOwed();
		show(ClosedStorePayoutsPage);
		expect(screen.getByRole("heading", { name: "商店已關閉" })).toBeTruthy();
		expect(screen.getByText(NOTICE)).toBeTruthy();
		expect(screen.getByRole("region", { name: "收款帳戶" })).toBeTruthy();
		expect(
			screen.getByRole("button", { name: "前往設定收款帳戶" }),
		).toBeTruthy();
		expect(state.options.length).toBeGreaterThan(0);
		for (const options of state.options) {
			expect(options).toMatchObject({ withoutSellerRole: true });
		}
		expect(router.replace).not.toHaveBeenCalled();
	});

	it.each([
		["款項已了結或沒有店", null],
		["營業中的賣家", { store: { status: StoreStatus.ACTIVE } }],
	])("%s：不顯示款項提示，回帳號首頁", (_name, init) => {
		if (init) myStore(init);
		else state.error = new ConnectError("none", Code.NotFound);
		show(ClosedStorePayoutsPage);
		expect(screen.queryByText(NOTICE)).toBeNull();
		expect(router.replace).toHaveBeenCalledWith("/account");
	});
});
