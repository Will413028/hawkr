// @vitest-environment jsdom

import {
	cleanup,
	fireEvent,
	render,
	renderHook,
	screen,
	waitFor,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CodedError, errorRef } from "@/lib/errors/coded";
import { errorRefTextFor } from "@/lib/i18n/error-ref-text";
import messages from "@/messages/zh-TW.json";
import ClarifyQuestionCard from "./ClarifyQuestionCard";
import ReferenceImagesField, {
	type ReferenceImageUpload,
} from "./ReferenceImagesField";
import {
	type AttachedImage,
	referenceImagesAnswerText,
	referenceImagesToProto,
} from "./reference-images";
import { useReferenceImageDraft } from "./useReferenceImageDraft";

function image(n: number): AttachedImage {
	return {
		key: `img-${n}`,
		referenceImageId: `img-${n}`,
		url: `https://media.example.com/i/thumb/${n}`,
	};
}

function mount(value: AttachedImage[], upload?: ReferenceImageUpload) {
	const onChange = vi.fn<(next: AttachedImage[]) => void>();
	const view = render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages,
			children: React.createElement(ReferenceImagesField, {
				value,
				onChange,
				upload,
			}),
		}),
	);
	const pick = (input: Element) =>
		fireEvent.change(input, {
			target: { files: [new File(["x"], "a.png", { type: "image/png" })] },
		});
	const inputs = () => view.container.querySelectorAll('input[type="file"]');
	return { onChange, pick, inputs };
}

vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({
		addresses: [],
		enabledRegionCodes: ["TW"],
		loading: false,
	}),
}));

function mountSpecQuestion(images: AttachedImage[], changed: boolean) {
	const onSkip = vi.fn();
	render(
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages,
			children: React.createElement(ClarifyQuestionCard, {
				question: {
					slotKey: "spec",
					prompt: "有指定的規格嗎？",
					options: [],
					allowFreeText: true,
					canSkip: true,
				},
				pending: false,
				addressReturnPath: "/assistant",
				onPick: vi.fn(),
				onSkip,
				referenceImages: {
					images,
					changed,
					uploading: false,
					setUploading: vi.fn(),
					setImages: vi.fn(),
				},
			}),
		}),
	);
	return onSkip;
}

afterEach(cleanup);

describe("參考圖欄位", () => {
	it("滿 3 張就沒有新增格，不到 3 張才有", () => {
		mount([image(1), image(2), image(3)]);
		expect(screen.queryByRole("button", { name: /新增參考圖/ })).toBeNull();
		expect(screen.getByRole("button", { name: /參考圖 3/ })).toBeTruthy();
		cleanup();
		mount([image(1), image(2)]);
		expect(screen.getByRole("button", { name: /新增參考圖/ })).toBeTruthy();
	});

	it("移除只拿掉那一張，其餘順序不變", () => {
		const { onChange } = mount([image(1), image(2), image(3)]);
		fireEvent.click(screen.getAllByRole("button", { name: "移除" })[1]);
		expect(onChange).toHaveBeenCalledWith([image(1), image(3)]);
	});

	it("上傳成功加在最後，送出時帶暫存 token", async () => {
		const upload = vi.fn<ReferenceImageUpload>(async () => ({
			stagedToken: "tok",
			previewUrl: "https://media.example.com/preview",
		}));
		const { onChange, pick, inputs } = mount([image(1)], upload);
		pick(inputs()[1]);
		await waitFor(() => expect(onChange).toHaveBeenCalled());
		const next = onChange.mock.calls[0][0];
		expect(
			referenceImagesToProto(next).images.map((item) => item.source),
		).toEqual([
			{ case: "referenceImageId", value: "img-1" },
			{ case: "stagedToken", value: "tok" },
		]);
	});

	it("上傳失敗顯示錯誤，已附的圖不動", async () => {
		const upload = vi.fn<ReferenceImageUpload>(async () => {
			throw new CodedError("upload.imageUnreadable");
		});
		const { onChange, pick, inputs } = mount([image(1)], upload);
		pick(inputs()[1]);
		expect((await screen.findByRole("alert")).textContent).toBe(
			errorRefTextFor("zh-TW", errorRef("upload.imageUnreadable")),
		);
		expect(onChange).not.toHaveBeenCalled();
	});

	it("規格問題的草稿從還在的圖開始", () => {
		const gone = { key: "gone", referenceImageId: "gone" };
		const { result } = renderHook(() =>
			useReferenceImageDraft("1", [gone, image(1)]),
		);
		expect(result.current.images).toEqual([image(1)]);
		expect(result.current.changed).toBe(false);
	});
});

describe("只附圖的回答", () => {
	it("泡泡文字是圖的張數", () => {
		expect(referenceImagesAnswerText(2)).toBe("參考圖 2 張");
	});
});

describe("規格問題的跳過", () => {
	it("附了新圖就不能跳過，圖不會不見", () => {
		const onSkip = mountSpecQuestion([image(1)], true);
		fireEvent.click(screen.getByRole("button", { name: "跳過" }));
		expect(onSkip).not.toHaveBeenCalled();
	});

	it("沒有附新圖可以跳過", () => {
		const onSkip = mountSpecQuestion([], false);
		fireEvent.click(screen.getByRole("button", { name: "跳過" }));
		expect(onSkip).toHaveBeenCalledWith({ slotKey: "spec", skip: true });
	});
});
