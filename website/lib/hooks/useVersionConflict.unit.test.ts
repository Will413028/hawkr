// @vitest-environment jsdom

import { renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { errorRef } from "@/lib/errors/coded";
import { errorRefTextFor } from "@/lib/i18n/error-ref-text";
import { useVersionConflict } from "./useVersionConflict";

vi.mock("next-intl", async (importOriginal) =>
	(await import("@/tests/mocks/next-intl-zh-tw")).nextIntlZhTW(importOriginal),
);

vi.mock("@/lib/i18n/ui-text", async () => {
	const { errorRefTextFor } = await import("@/lib/i18n/error-ref-text");
	return {
		useErrorRefText: () => (ref: Parameters<typeof errorRefTextFor>[1]) =>
			errorRefTextFor("zh-TW", ref),
	};
});

describe("useVersionConflict", () => {
	it("重新載入、採用最新版本、通知預設提示", async () => {
		const adopt = vi.fn();
		const notify = vi.fn();
		const { result } = renderHook(() =>
			useVersionConflict({
				reload: async () => ({ etag: "e9" }),
				adopt,
				notify,
				notice: "已更新",
			}),
		);
		expect(await result.current()).toBe(true);
		expect(adopt).toHaveBeenCalledWith({ etag: "e9" });
		expect(notify).toHaveBeenCalledWith("已更新");
	});

	it("呼叫端可以覆寫提示，adopt 回傳的字串優先", async () => {
		const notify = vi.fn();
		const { result, rerender } = renderHook(
			({ adoptResult }: { adoptResult?: string }) =>
				useVersionConflict({
					reload: async () => null,
					adopt: () => adoptResult,
					notify,
					notice: "預設",
				}),
			{ initialProps: {} },
		);
		await result.current("覆寫");
		expect(notify).toHaveBeenLastCalledWith("覆寫");
		rerender({ adoptResult: "已取消" });
		await result.current("覆寫");
		expect(notify).toHaveBeenLastCalledWith("已取消");
	});

	it("載入失敗：不採用、通知失敗提示、回 false", async () => {
		const adopt = vi.fn();
		const notify = vi.fn();
		const { result } = renderHook(() =>
			useVersionConflict({
				reload: async () => {
					throw new Error("down");
				},
				adopt,
				notify,
				notice: "已更新",
			}),
		);
		expect(await result.current()).toBe(false);
		expect(adopt).not.toHaveBeenCalled();
		expect(notify).toHaveBeenCalledWith(
			errorRefTextFor("zh-TW", errorRef("common.versionReloadFailed")),
		);
	});

	it("呼叫端給了失敗提示就用它", async () => {
		const notify = vi.fn();
		const { result } = renderHook(() =>
			useVersionConflict({
				reload: async () => {
					throw new Error("down");
				},
				adopt: vi.fn(),
				notify,
				notice: "已更新",
				reloadFailed: "報價載入失敗",
			}),
		);
		expect(await result.current()).toBe(false);
		expect(notify).toHaveBeenCalledWith("報價載入失敗");
	});
});
