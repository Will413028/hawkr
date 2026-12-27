// @vitest-environment jsdom

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	type Enforcement,
	EnforcementKind,
	EnforcementSchema,
	EnforcementState,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { MeasureRequestState } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	detail: {} as Record<string, unknown>,
	list: {} as Record<string, unknown>,
	submit: vi.fn(),
}));
vi.mock("@/features/enforcement/hooks", () => ({
	useMyEnforcement: () => mocks.detail,
	useMyEnforcements: () => mocks.list,
}));
vi.mock("@/features/enforcement/api", () => ({
	submitEnforcementAppeal: mocks.submit,
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		href,
		children,
		className,
	}: {
		href: string;
		children: React.ReactNode;
		className?: string;
	}) => React.createElement("a", { href, className }, children),
}));

import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import EnforcementDetailClient from "./EnforcementDetailClient";
import EnforcementsClient from "./EnforcementsClient";

function at(iso: string) {
	return timestampFromDate(new Date(iso));
}

function enforcement(
	overrides: MessageInitShape<typeof EnforcementSchema> = {},
): Enforcement {
	return create(EnforcementSchema, {
		id: "e1",
		kind: EnforcementKind.BUYER_RESTRICTION,
		state: EnforcementState.ACTIVE,
		category: PolicyCategory.SPAM,
		statement: "平台說明內容",
		createTime: at("2026-01-01T00:00:00Z"),
		canAppeal: true,
		appealDeadline: at("2026-07-04T00:00:00Z"),
		...overrides,
	});
}

function appeal(state: MeasureRequestState, decisionReason = "") {
	return {
		$typeName: "hawkr.moderation.v1alpha1.EnforcementAppeal" as const,
		state,
		reason: "我的申覆理由",
		submitTime: at("2026-01-02T00:00:00Z"),
		decisionReason,
		decideTime: decisionReason ? at("2026-01-03T00:00:00Z") : undefined,
	};
}

const adopt = vi.fn();
const refetch = vi.fn();

function showDetail(item: Enforcement) {
	mocks.detail = {
		enforcement: item,
		loading: false,
		error: null,
		notFound: false,
		adopt,
		refetch,
	};
	return render(
		React.createElement(EnforcementDetailClient, { enforcementId: item.id }),
		{ wrapper: IntlTestWrapper },
	);
}

function submitButton() {
	return screen.queryByRole("button", { name: "送出申覆" });
}

function text() {
	return document.body.textContent ?? "";
}

beforeEach(() => {
	mocks.submit.mockReset();
	adopt.mockReset();
	refetch.mockReset();
});
afterEach(cleanup);

describe("EnforcementDetailClient", () => {
	it("生效中的處分顯示說明、影響範圍、申覆期限與表單", () => {
		showDetail(enforcement());

		expect(text()).toContain("限制買家功能");
		expect(text()).toContain("生效中");
		expect(text()).toContain("直到解除");
		expect(text()).toContain("平台說明內容");
		expect(text()).toContain("受限期間無法下單");
		expect(text()).toContain("申覆期限：");
		expect(text()).not.toContain("被隱藏的內容");
		expect(submitButton()).not.toBeNull();
	});

	it("到期的處分在期限內仍能申覆", () => {
		showDetail(
			enforcement({
				state: EnforcementState.ENDED,
				endTime: at("2026-02-01T00:00:00Z"),
			}),
		);

		expect(text()).toContain("已結束");
		expect(text()).not.toContain("直到解除");
		expect(submitButton()).not.toBeNull();
	});

	it("撤銷的處分沒有表單與迄時間，說明原因", () => {
		showDetail(
			enforcement({
				state: EnforcementState.REVOKED,
				canAppeal: false,
				endTime: at("2027-02-01T00:00:00Z"),
			}),
		);

		expect(text()).toContain("已撤銷");
		expect(text()).not.toContain("結束時間：");
		expect(text()).not.toContain("影響範圍");
		expect(text()).toContain("這筆處分已撤銷，不需要申覆。");
		expect(text()).not.toContain("直到解除");
		expect(text()).not.toContain("申覆期限：");
		expect(submitButton()).toBeNull();
	});

	it.each([EnforcementKind.WARNING, EnforcementKind.HIDDEN_CONTENT])(
		"沒有期間的處分（%s）不顯示結束時間",
		(kind) => {
			showDetail(enforcement({ kind }));

			expect(text()).toContain("生效中");
			expect(text()).not.toContain("結束時間：");
		},
	);

	it("超過期限沒有表單，說明原因", () => {
		showDetail(enforcement({ canAppeal: false }));

		expect(text()).toContain("申覆期限已過，無法再申覆。");
		expect(submitButton()).toBeNull();
	});

	it.each([
		[MeasureRequestState.PENDING, "申覆審核中", ""],
		[MeasureRequestState.ACCEPTED, "申覆已通過", "確認是誤判"],
		[MeasureRequestState.REJECTED, "申覆已駁回", "維持原處分"],
	])("已申覆（%s）顯示內容與結果，沒有表單", (state, label, reason) => {
		showDetail(
			enforcement({ canAppeal: false, appeal: appeal(state, reason) }),
		);

		expect(text()).toContain(label);
		expect(text()).toContain("我的申覆理由");
		expect(text()).toContain(reason);
		expect(text()).toContain("這筆處分已經申覆過，每筆只能申覆一次。");
		expect(submitButton()).toBeNull();
	});

	it("隱藏的內容已刪除時仍顯示凍結的文字", () => {
		showDetail(
			enforcement({
				kind: EnforcementKind.HIDDEN_CONTENT,
				hiddenContent: {
					$typeName: "hawkr.moderation.v1alpha1.HiddenEnforcementContent",
					kind: ReportTargetKind.COMMENT,
					contentId: "c1",
					body: "已刪除留言的原文",
				},
			}),
		);

		expect(text()).toContain("隱藏內容");
		expect(text()).toContain("被隱藏的內容");
		expect(text()).toContain("留言");
		expect(text()).toContain("已刪除留言的原文");
		expect(text()).toContain("被隱藏的內容不再公開顯示");
	});

	it("同一次填寫重送沿用同一個 request_id，改了內容才換", async () => {
		mocks.submit.mockRejectedValue(new ConnectError("x", Code.Unavailable));
		showDetail(enforcement());
		const field = screen.getByLabelText(/申覆理由/);
		const send = async (calls: number) => {
			fireEvent.click(screen.getByRole("button", { name: "送出申覆" }));
			await waitFor(() => expect(mocks.submit).toHaveBeenCalledTimes(calls));
			await screen.findByRole("alert");
		};

		fireEvent.change(field, { target: { value: "這是誤判" } });
		await send(1);
		await send(2);
		fireEvent.change(field, { target: { value: "這是誤判，請再看一次" } });
		await send(3);

		const ids = mocks.submit.mock.calls.map(([input]) => input.requestId);
		expect(ids[0]).toMatch(/^[0-9a-f-]{36}$/);
		expect(ids[1]).toBe(ids[0]);
		expect(ids[2]).not.toBe(ids[0]);
	});

	it("空白理由不送出", () => {
		showDetail(enforcement());

		fireEvent.click(screen.getByRole("button", { name: "送出申覆" }));

		expect(mocks.submit).not.toHaveBeenCalled();
		expect(text()).toContain("請填寫申覆理由");
	});

	it("送出成功交給呼叫端更新畫面", async () => {
		const latest = enforcement({ canAppeal: false });
		mocks.submit.mockResolvedValue({ enforcement: latest });
		showDetail(enforcement());

		fireEvent.change(screen.getByLabelText(/申覆理由/), {
			target: { value: " 這是誤判 " },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出申覆" }));

		await waitFor(() => expect(adopt).toHaveBeenCalledWith(latest));
		expect(mocks.submit.mock.calls[0][0].reason).toBe("這是誤判");
	});

	it("伺服器拒絕（已不能申覆）時顯示訊息並重讀", async () => {
		mocks.submit.mockRejectedValue(
			new ConnectError("x", Code.FailedPrecondition),
		);
		showDetail(enforcement());

		fireEvent.change(screen.getByLabelText(/申覆理由/), {
			target: { value: "這是誤判" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出申覆" }));

		await waitFor(() => expect(refetch).toHaveBeenCalled());
		expect(screen.getByRole("alert")).toBeTruthy();
	});
});

describe("EnforcementsClient", () => {
	function showList(items: Enforcement[]) {
		mocks.list = {
			enforcements: items,
			loading: false,
			error: null,
			hasMore: false,
			loadingMore: false,
			loadMore: vi.fn(),
			refetch: vi.fn(),
		};
		return render(React.createElement(EnforcementsClient), {
			wrapper: IntlTestWrapper,
		});
	}

	it("一筆一張卡片，連到該筆詳情", () => {
		showList([
			enforcement(),
			enforcement({ id: "e2", kind: EnforcementKind.WARNING }),
		]);

		expect(
			screen.getAllByRole("link").map((a) => a.getAttribute("href")),
		).toEqual(["/account/enforcements/e1", "/account/enforcements/e2"]);
		expect(text()).toContain("警告");
		expect(text()).toContain("垃圾訊息");
	});

	it("沒有紀錄顯示空清單", () => {
		showList([]);

		expect(text()).toContain("尚無措施紀錄");
	});
});
