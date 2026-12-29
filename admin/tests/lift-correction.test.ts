import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { createRouterTransport } from "@connectrpc/connect";
import { EvidenceImageSchema } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import {
	CorrectionEntry,
	LiftReason,
	MeasureSchema,
	SampleCorrectionSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";

import {
	bodyText,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	until,
} from "./fixtures/dom-harness";

const RevokeDialog = requireFromTest(
	"../src/app/admin/measures/[id]/RevokeMeasureDialog",
).default as unknown;
const Corrections = requireFromTest(
	"../src/app/admin/governance/SampleCorrectionsSection",
).default as unknown;
const { ViolatingImagesField } = requireFromTest(
	"../src/app/admin/governance/ViolatingImagesField",
) as { ViolatingImagesField: unknown };
const { evidenceViolatingImages, EMPTY_IMAGE_SELECTION } = requireFromTest(
	"../src/app/admin/governance/violating-images",
) as typeof import("../src/app/admin/governance/violating-images");
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const h = React.createElement as (...args: unknown[]) => unknown;

const transport = () =>
	createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listSameImageSamples: () => ({ samples: [] }),
		} as never);
	});

function buttonNamed(text: string): HTMLButtonElement | undefined {
	return [...dom.window.document.querySelectorAll("button")].find(
		(b) => b.textContent === text,
	) as HTMLButtonElement | undefined;
}

async function openRevoke(liftReasonRequired: boolean, sent: unknown[][]) {
	const measure = create(MeasureSchema, { id: "m1", liftReasonRequired });
	const m = mount(
		h(RevokeDialog, {
			measure,
			onClose: () => {},
			onConfirm: async (...args: unknown[]) => {
				sent.push(args);
			},
		}),
		transport(),
	);
	await m.render({ settle: false });
	const select = dom.window.document.getElementById(
		"revoke-measure-reason",
	) as HTMLSelectElement;
	await React.act(async () => {
		select.value = "1";
		select.dispatchEvent(new dom.window.Event("change", { bubbles: true }));
	});
	return m;
}

test("撤銷內容比對的處置要選解除原因；其他措施沒有這個欄位也不送", async () => {
	const sent: unknown[][] = [];
	const other = await openRevoke(false, sent);
	assert.doesNotMatch(bodyText(), /解除原因/u);
	await clickElement(buttonNamed("確認撤銷") as HTMLButtonElement);
	assert.equal(sent[0]?.length, 2);
	await other.unmount();

	const matched = await openRevoke(true, sent);
	assert.equal(buttonNamed("確認撤銷")?.disabled, true);
	const radio = [...dom.window.document.querySelectorAll("label")]
		.find((l) => l.textContent === "這件沒有違規")
		?.querySelector("input");
	assert.ok(radio);
	await clickElement(radio);
	await clickElement(buttonNamed("確認撤銷") as HTMLButtonElement);
	assert.deepEqual(sent[1]?.[2], {
		reason: LiftReason.NO_VIOLATION,
		seenSampleIds: [],
	});
	await matched.unmount();
});

test("判錯紀錄：只有可重新啟用的紀錄有按鈕，按下送出紀錄 ID", async () => {
	const sent: string[] = [];
	const corrections = [
		create(SampleCorrectionSchema, {
			id: "c1",
			entry: CorrectionEntry.REVOKE,
			reason: LiftReason.WRONG_SAMPLE,
			disabledSampleCount: 2,
			canReactivate: true,
		}),
		create(SampleCorrectionSchema, {
			id: "c2",
			entry: CorrectionEntry.REVIEW_RELEASE,
			reason: LiftReason.NO_VIOLATION,
		}),
	];
	const m = mount(
		h(
			ToastProvider,
			null,
			h(Corrections, {
				corrections,
				onReactivate: async (id: string) => {
					sent.push(id);
				},
			}),
		),
		transport(),
	);
	await m.render({ settle: false });
	assert.match(bodyText(), /撤銷措施・樣本錯了・停用樣本 2 筆/u);
	assert.match(bodyText(), /待審放行・這件沒有違規/u);
	const buttons = [...dom.window.document.querySelectorAll("button")].filter(
		(b) => b.textContent === "重新啟用樣本",
	);
	assert.equal(buttons.length, 1);
	await clickElement(buttons[0]);
	await until(() => sent.length === 1, "重新啟用的請求");
	assert.deepEqual(sent, ["c1"]);
	await m.unmount();
});

test("選圖：只有判過沒有問題的圖標示提示，仍可勾選", async () => {
	const images = evidenceViolatingImages([
		create(EvidenceImageSchema, {
			originalAssetId: "a1",
			previousClearanceTime: timestampFromDate(new Date()),
			repostDetectable: true,
		}),
		create(EvidenceImageSchema, {
			originalAssetId: "a2",
			repostDetectable: true,
		}),
	]);
	const m = mount(
		h(ViolatingImagesField, {
			images,
			value: EMPTY_IMAGE_SELECTION,
			disabled: false,
			onChange: () => {},
		}),
		transport(),
	);
	await m.render({ settle: false });
	const items = [...dom.window.document.querySelectorAll("li")];
	assert.match(items[0].textContent ?? "", /先前判定沒有問題/u);
	assert.doesNotMatch(items[1].textContent ?? "", /先前判定沒有問題/u);
	assert.equal(items[0].querySelector("input")?.disabled, false);
	await m.unmount();
});
