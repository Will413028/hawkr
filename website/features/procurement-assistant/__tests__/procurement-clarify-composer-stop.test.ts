/** @vitest-environment jsdom */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { uiTextFor } from "@/lib/i18n/ui-text";
import zhTW from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { ProcurementClarifyComposer } from "../ProcurementClarifyChat";
import { runCancelCopy } from "../runtime-snapshot-contract";
import type { RunCancelState } from "../useProcurementSession";

vi.mock("@/lib/i18n/ui-text", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/lib/i18n/ui-text")>();
	return { ...actual, useUiText: () => actual.uiTextFor("zh-TW") };
});

const ut = uiTextFor("zh-TW");

class NoopResizeObserver {
	observe() {}
	unobserve() {}
	disconnect() {}
}

beforeAll(() => {
	vi.stubGlobal("ResizeObserver", NoopResizeObserver);
	vi.stubGlobal("matchMedia", (query: string) => ({
		matches: false,
		media: query,
		onchange: null,
		addEventListener: () => {},
		removeEventListener: () => {},
		addListener: () => {},
		removeListener: () => {},
		dispatchEvent: () => false,
	}));
});

afterEach(cleanup);

function renderComposer(
	overrides: {
		pending?: boolean;
		canStop?: boolean;
		stopState?: RunCancelState;
		onStop?: () => void;
	} = {},
) {
	const onStop = overrides.onStop ?? vi.fn();
	render(
		React.createElement(ProcurementClarifyComposer, {
			pending: overrides.pending ?? true,
			value: "",
			onValueChange: () => {},
			onSubmit: () => {},
			canStop: overrides.canStop ?? true,
			stopState: overrides.stopState ?? { status: "idle" },
			onStop,
		}),
		{ wrapper: IntlTestWrapper },
	);
	return { onStop };
}

function stopButton(): HTMLButtonElement {
	return screen.getByTestId("agent-stop-run") as HTMLButtonElement;
}

function notice(): string {
	return screen.getByTestId("agent-stop-status").textContent ?? "";
}

describe("composer 的停止鈕", () => {
	it("拿得到這一輪的 run 與版本時按得下去，並呼叫 onStop", () => {
		const { onStop } = renderComposer();
		const button = stopButton();
		expect(button.disabled).toBe(false);
		fireEvent.click(button);
		expect(onStop).toHaveBeenCalledTimes(1);
	});

	it("文案不再標「規劃中」——能力已經上線，標成未上線就是另一種誤導", () => {
		renderComposer();
		expect(stopButton().textContent ?? "").toContain("停止處理");
		expect(stopButton().textContent ?? "").not.toContain("規劃中");
	});

	it("拿不到 run 或版本時看得到但按不下去，且說明為什麼", () => {
		const { onStop } = renderComposer({ canStop: false });
		const button = stopButton();
		expect(button).toBeTruthy();
		expect(button.disabled).toBe(true);
		fireEvent.click(button);
		expect(onStop).not.toHaveBeenCalled();
		expect(
			screen.getByText(zhTW.errors.procurement.stopUnavailable),
		).toBeTruthy();
	});

	it("不在執行中就沒有停止鈕", () => {
		renderComposer({ pending: false });
		expect(screen.queryByTestId("agent-stop-run")).toBeNull();
	});

	it("命令在途時不得重複送出", () => {
		const { onStop } = renderComposer({ stopState: { status: "requesting" } });
		const button = stopButton();
		expect(button.disabled).toBe(true);
		fireEvent.click(button);
		expect(onStop).not.toHaveBeenCalled();
	});

	it("REQUESTED 講「正在停止」，按鈕收起來不再接受第二次", () => {
		renderComposer({
			stopState: { status: "settled", disposition: "REQUESTED" },
		});
		expect(notice()).toBe(runCancelCopy(ut, "REQUESTED"));
		expect(stopButton().disabled).toBe(true);
	});

	it("另外三個 disposition 都講「這一輪已經到終點」，不宣稱結果被作廢", () => {
		for (const disposition of [
			"ALREADY_CANCELLED",
			"ALREADY_TERMINAL",
			"TOO_LATE",
		] as const) {
			cleanup();
			renderComposer({ stopState: { status: "settled", disposition } });
			const text = notice();
			expect(text).toBe(runCancelCopy(ut, disposition));
			expect(text).not.toContain("正在停止");
			expect(text).not.toContain("已為您取消");
			expect(stopButton().disabled).toBe(true);
		}
	});

	it("命令沒有成立（非 CAS 的錯誤）時可以重試", () => {
		const { onStop } = renderComposer({
			stopState: { status: "error", detail: "停止沒有送出，請重試。" },
		});
		expect(notice()).toBe("停止沒有送出，請重試。");
		const button = stopButton();
		expect(button.disabled).toBe(false);
		fireEvent.click(button);
		expect(onStop).toHaveBeenCalledTimes(1);
	});
});
