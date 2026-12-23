import {
	type GetMyOnboardingResponse,
	OnboardingAction,
	OnboardingTaskId,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { createTranslator } from "next-intl";
import { describe, expect, it } from "vitest";
import { uiTextFor } from "@/lib/i18n/ui-text";
import { messagesFor } from "@/lib/intl/config";
import {
	onboardingFixture,
	requiredFixture,
} from "@/lib/seller/onboarding-fixtures";
import { buildOnboardingTasks, type OnboardingTask } from "./onboardingTasks";

const ut = uiTextFor("zh-TW");
const text = createTranslator({
	locale: "zh-TW",
	messages: messagesFor("zh-TW"),
	namespace: "content.storefront",
});
const A = OnboardingAction;
const ID = OnboardingTaskId;
const S = OnboardingTaskState;

function build(
	onboarding: GetMyOnboardingResponse | null = requiredFixture(
		{ state: S.ACTION_REQUIRED, action: A.NONE },
		{ state: S.ACTION_REQUIRED, action: A.NONE },
		{ state: S.ACTION_REQUIRED, action: A.NONE },
	),
	options: { productCount?: number | null } = {},
): OnboardingTask[] {
	return buildOnboardingTasks({
		ut,
		text,
		my: null,
		onboarding,
		productCount: options.productCount ?? 0,
	});
}

const task = (tasks: OnboardingTask[], id: string): OnboardingTask => {
	const found = tasks.find((entry) => entry.id === id);
	if (!found) throw new Error(`task ${id} not found`);
	return found;
};
const required = (tasks: OnboardingTask[]) =>
	tasks.filter((entry) => entry.group === "required");
const recommended = (tasks: OnboardingTask[]) =>
	tasks.filter((entry) => entry.group === "recommended");

describe("公開前必須 comes from the server's GetMyOnboarding", () => {
	it("keeps server order and shows its title and status verbatim", () => {
		const summary = onboardingFixture([
			{
				id: ID.PROFILE,
				state: S.ACTION_REQUIRED,
				title: "伺服器標題X",
				status: "伺服器狀態X",
			},
			{
				id: ID.PLATFORM_REVIEW,
				state: S.IN_PROGRESS,
				title: "伺服器標題Y",
				status: "伺服器狀態Y",
			},
			{
				id: ID.PAYMENT_ACCOUNT,
				state: S.LOCKED,
				title: "伺服器標題Z",
				status: "伺服器狀態Z",
			},
		]);
		expect(
			required(build(summary)).map((entry) => [
				entry.id,
				entry.title,
				entry.statusLabel,
			]),
		).toEqual([
			["profile", "伺服器標題X", "伺服器狀態X"],
			["platform_review", "伺服器標題Y", "伺服器狀態Y"],
			["payment_account", "伺服器標題Z", "伺服器狀態Z"],
		]);
	});

	it("completed and locked depend only on their explicit server states", () => {
		for (const [state, completed, locked] of [
			[S.COMPLETED, true, false],
			[S.LOCKED, false, true],
			[S.ACTION_REQUIRED, false, false],
			[S.IN_PROGRESS, false, false],
			[S.UNKNOWN, false, false],
			[S.UNSPECIFIED, false, false],
			[99 as OnboardingTaskState, false, false],
		] as const) {
			const entry = task(
				build(onboardingFixture([{ id: ID.PLATFORM_REVIEW, state }])),
				"platform_review",
			);
			expect([entry.completed, entry.locked], String(state)).toEqual([
				completed,
				locked,
			]);
		}
	});

	it("UNKNOWN keeps the server status and has no action", () => {
		const entry = task(
			build(
				onboardingFixture([
					{
						id: ID.PAYMENT_ACCOUNT,
						state: S.UNKNOWN,
						action: A.NONE,
						status: "伺服器說讀不到",
					},
				]),
			),
			"payment_account",
		);
		expect(entry.statusLabel).toBe("伺服器說讀不到");
		expect(entry.completed).toBe(false);
		expect(entry.locked).toBe(false);
		expect(entry.next).toBeUndefined();
	});

	it("required state follows the summary independently of the local seller snapshot", () => {
		const summary = requiredFixture(
			{ state: S.COMPLETED, action: A.NONE },
			{ state: S.ACTION_REQUIRED, action: A.SUBMIT_CERTIFICATION },
			{ state: S.LOCKED, action: A.NONE },
		);
		expect(required(build(summary)).map((entry) => entry.completed)).toEqual([
			true,
			false,
			false,
		]);
	});

	it("action labels and destinations come from the action contract", () => {
		const cases = [
			[A.EDIT_PROFILE, "去設定", "/seller-center/me"],
			[
				A.SUBMIT_CERTIFICATION,
				"前往商家認證",
				"/seller-center/me/certifications",
			],
			[
				A.START_PAYMENT_ONBOARDING,
				"前往設定收款帳戶",
				"/seller-center/me/certifications",
			],
			[A.CONTACT_SUPPORT, "聯絡客服", "/contact"],
		] as const;
		for (const [action, label, href] of cases) {
			const entry = task(
				build(
					onboardingFixture([
						{ id: ID.PROFILE, state: S.ACTION_REQUIRED, action },
					]),
				),
				"profile",
			);
			expect(entry.next).toMatchObject({ kind: "link", label, href });
		}
		for (const action of [A.NONE, A.UNSPECIFIED, 99 as OnboardingAction]) {
			const entry = task(
				build(
					onboardingFixture([
						{ id: ID.PROFILE, state: S.ACTION_REQUIRED, action },
					]),
				),
				"profile",
			);
			expect(entry.next).toBeUndefined();
		}
	});

	it("maps EDIT_SHIPPING_FEE to the shipping fee settings screen", () => {
		const entry = task(
			build(
				onboardingFixture([
					{
						id: ID.SHIPPING_FEE,
						state: S.ACTION_REQUIRED,
						action: A.EDIT_SHIPPING_FEE,
					},
				]),
			),
			"shipping_fee",
		);
		expect(entry.next).toMatchObject({
			kind: "link",
			href: "/seller-center/me/shipping",
			label: "設定運費",
		});
	});

	it("task presentation depends on task id, not state", () => {
		const present = (state: OnboardingTaskState) => {
			const entry = task(
				build(onboardingFixture([{ id: ID.PLATFORM_REVIEW, state }])),
				"platform_review",
			);
			return [
				entry.icon,
				entry.panelTitle,
				entry.panelDescription,
				entry.description,
			];
		};
		expect(present(S.COMPLETED)).toEqual(present(S.LOCKED));
		expect(present(S.COMPLETED)).toEqual(present(S.UNKNOWN));
	});

	it("catalog descriptions and panel copy are attached by task id", () => {
		const entries = required(
			build(
				onboardingFixture([
					{ id: ID.PROFILE, state: S.COMPLETED },
					{ id: ID.PLATFORM_REVIEW, state: S.COMPLETED },
					{ id: ID.PAYMENT_ACCOUNT, state: S.COMPLETED },
				]),
			),
		);
		expect(
			entries.map((entry) => [entry.description, entry.panelTitle]),
		).toEqual([
			["店名、logo 與所在地。", "完成商店資料"],
			["商家資料與統編的平台審核。", "完成平台審核"],
			["向金流商設定身分與銀行資料。", "設定收款帳戶"],
		]);
	});

	it("no summary omits required tasks while recommended tasks remain", () => {
		expect(required(build(null))).toEqual([]);
		expect(recommended(build(null)).map((entry) => entry.id)).toEqual([
			"product",
			"description",
		]);
	});

	it("skips UNSPECIFIED and renders unknown ids with server copy and action", () => {
		const entries = required(
			build(
				onboardingFixture([
					{ id: ID.UNSPECIFIED, state: S.ACTION_REQUIRED },
					{ id: ID.PROFILE, state: S.COMPLETED },
					{
						id: 77 as OnboardingTaskId,
						state: S.ACTION_REQUIRED,
						action: A.CONTACT_SUPPORT,
						title: "未來任務標題",
						status: "未來任務狀態",
					},
				]),
			),
		);
		expect(entries.map((entry) => entry.id)).toEqual([
			"profile",
			"required_77",
		]);
		expect(task(entries, "required_77")).toMatchObject({
			title: "未來任務標題",
			statusLabel: "未來任務狀態",
			next: { kind: "link", href: "/contact" },
		});
	});
});

describe("建議完成", () => {
	it("contains product and store description only", () => {
		expect(recommended(build()).map((entry) => entry.id)).toEqual([
			"product",
			"description",
		]);
	});

	it("the first product is never locked", () => {
		expect(task(build(), "product").locked).toBeFalsy();
	});

	it("completion follows the product count; store description remains a separate step", () => {
		expect(
			task(build(undefined, { productCount: 2 }), "product").completed,
		).toBe(true);
		expect(
			task(build(undefined, { productCount: 0 }), "product").completed,
		).toBe(false);
		expect(
			task(build(undefined, { productCount: null }), "product").completed,
		).toBe(false);
		expect(task(build(), "description").completed).toBe(false);
	});

	it("no task asks the seller to publish a post first", () => {
		const entries = build();
		expect(
			entries.some((entry) => entry.id === ("post" as OnboardingTask["id"])),
		).toBe(false);
		for (const entry of entries) {
			expect(
				`${entry.description}${entry.panelDescription}${entry.statusLabel}`,
			).not.toMatch(/發布動態|發布.*動態/);
		}
	});
});
