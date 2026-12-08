import { expect, test } from "@playwright/test";

const BOTTOM_NAV_BREAKPOINT = 840;

const TOAST_DOCK_OFFSET =
	"calc(var(--mobile-bottom-nav-height) + var(--mobile-bottom-nav-bottom) + 12px)";

const PAGE_CONTENT_BREATHING_PX = 16;

const TOAST_BREATHING_PX = 12;

const ATTACHMENT_PICKER_OFFSET =
	"calc(var(--mobile-bottom-nav-height) + var(--mobile-bottom-nav-bottom))";

const ATTACHMENT_PICKER_BREATHING_PX = 0;

const TOLERANCE_PX = 2;

function px(value: string): number {
	const n = Number.parseFloat(value);
	expect(Number.isFinite(n), `無法解析為 px 數值：${value}`).toBe(true);
	return n;
}

test("宣告的底部導覽列幾何 == 實際渲染幾何，且淨空不與其重疊", {
	tag: ["@ui", "@live"],
}, async ({ page, viewport }) => {
	test.skip(
		!viewport || viewport.width >= BOTTOM_NAV_BREAKPOINT,
		`mobile-only：底部導覽列在 ≥${BOTTOM_NAV_BREAKPOINT}px 是 display:none`,
	);

	await page.goto("/", { waitUntil: "domcontentloaded" });

	const nav = page.getByRole("navigation", { name: "手機底部導覽" });
	await expect(nav).toBeVisible();

	await page.evaluate(() => document.fonts.ready);

	const geo = await page.evaluate(
		([toastOffsetExpr, pickerOffsetExpr]) => {
			const root = getComputedStyle(document.documentElement);
			const el = document.querySelector<HTMLElement>(
				'nav[aria-label="手機底部導覽"]',
			);
			if (!el) throw new Error("底部導覽列不存在");
			const s = getComputedStyle(el);
			const rect = el.getBoundingClientRect();

			const probeFromBottom = (expr: string): number => {
				const probe = document.createElement("div");
				probe.style.position = "fixed";
				probe.style.left = "0";
				probe.style.height = "0";
				probe.style.width = "1px";
				probe.style.bottom = expr;
				document.body.appendChild(probe);
				const bottom = probe.getBoundingClientRect().bottom;
				probe.remove();
				return window.innerHeight - bottom;
			};

			const pageContent = document.querySelector(".page-content");

			return {
				declaredHeight: root
					.getPropertyValue("--mobile-bottom-nav-height")
					.trim(),
				declaredBottom: root
					.getPropertyValue("--mobile-bottom-nav-bottom")
					.trim(),
				display: s.display,
				computedBottom: s.bottom,
				renderedHeight: rect.height,
				occupiedFromBottom: window.innerHeight - rect.top,
				toastBaselineFromBottom: probeFromBottom(toastOffsetExpr),
				attachmentPickerBaselineFromBottom: probeFromBottom(pickerOffsetExpr),
				safeAreaInsetBottom: probeFromBottom("env(safe-area-inset-bottom)"),
				pageContentPadBottom: pageContent
					? getComputedStyle(pageContent).paddingBottom
					: null,
				innerHeight: window.innerHeight,
			};
		},
		[TOAST_DOCK_OFFSET, ATTACHMENT_PICKER_OFFSET] as const,
	);

	expect(geo.display).toBe("grid");

	const declaredHeight = px(geo.declaredHeight);
	expect(
		Math.abs(declaredHeight - geo.renderedHeight),
		`--mobile-bottom-nav-height 宣告 ${geo.declaredHeight}，實際渲染 ${geo.renderedHeight}px。` +
			`改過 MobileBottomNav 的 padding / icon 尺寸 / 標籤字級就要同步這個變數。`,
	).toBeLessThanOrEqual(TOLERANCE_PX);

	expect(
		px(geo.declaredBottom),
		`--mobile-bottom-nav-bottom 宣告 ${geo.declaredBottom}，元件實際 bottom 為 ${geo.computedBottom}`,
	).toBeCloseTo(px(geo.computedBottom), 1);

	expect(geo.pageContentPadBottom).not.toBeNull();
	const pad = px(geo.pageContentPadBottom as string);
	expect(
		pad,
		`page-content padding-bottom (${pad}px) 必須 ≥ 導覽列佔用高度 (${geo.occupiedFromBottom}px)`,
	).toBeGreaterThanOrEqual(geo.occupiedFromBottom);
	const padBreathing = pad - geo.occupiedFromBottom;
	expect(
		Math.abs(padBreathing - PAGE_CONTENT_BREATHING_PX),
		`page-content 底部留白為 ${padBreathing}px，設計意圖是 ${PAGE_CONTENT_BREATHING_PX}px。` +
			`差距即為「宣告值 − 實際渲染高度」的漂移量。`,
	).toBeLessThanOrEqual(TOLERANCE_PX);

	const toastGap = geo.toastBaselineFromBottom - geo.occupiedFromBottom;
	expect(
		toastGap,
		`toast 底緣 (${geo.toastBaselineFromBottom}px) 必須高於導覽列頂緣 (${geo.occupiedFromBottom}px)`,
	).toBeGreaterThan(0);
	expect(
		Math.abs(toastGap - TOAST_BREATHING_PX),
		`toast 與導覽列的間距為 ${toastGap}px，設計意圖是 ${TOAST_BREATHING_PX}px。` +
			`差距即為「宣告值 − 實際渲染高度」的漂移量。`,
	).toBeLessThanOrEqual(TOLERANCE_PX);

	const pickerGap =
		geo.attachmentPickerBaselineFromBottom - geo.occupiedFromBottom;
	expect(
		Math.abs(pickerGap - ATTACHMENT_PICKER_BREATHING_PX),
		`.attachment-picker 底緣 (${geo.attachmentPickerBaselineFromBottom}px) 與導覽列頂緣 ` +
			`(${geo.occupiedFromBottom}px) 的間距為 ${pickerGap}px，設計意圖是 ` +
			`${ATTACHMENT_PICKER_BREATHING_PX}px（切齊）。`,
	).toBeLessThanOrEqual(TOLERANCE_PX);

	expect(
		geo.safeAreaInsetBottom,
		"env(safe-area-inset-bottom) 在瀏覽器模擬環境應為 0；" +
			"若不再為 0，navigation-final.css 與 messages.css 的「不准寫 env()」註解需重新評估",
	).toBe(0);
});
