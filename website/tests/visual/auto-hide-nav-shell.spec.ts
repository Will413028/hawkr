import { expect, test } from "@playwright/test";
import { gotoThemed } from "./_helpers";

const TIMING = "cubic-bezier(0.22, 1, 0.36, 1)";

test.describe("AutoHideNavShell CSS → Tailwind — computed-style gate", {
	tag: ["@ui", "@live"],
}, () => {
	test("shell + edge positional tokens", async ({ page, viewport }) => {
		const isMobile = !!viewport && viewport.width <= 768;

		await gotoThemed(page, "/", "light");

		const wrapper = page.locator(".auto-nav");
		await expect(wrapper).toBeAttached();
		const edge = page.locator('.auto-nav + [aria-hidden="true"]');
		await expect(edge).toBeAttached();

		const w = await wrapper.evaluate((el) => {
			const s = getComputedStyle(el);
			return {
				position: s.position,
				top: s.top,
				zIndex: s.zIndex,
				pad: s.paddingTop,
				bg: s.backgroundColor,
				willChange: s.willChange,
				transProp: s.transitionProperty,
				transDur: s.transitionDuration,
				transTiming: s.transitionTimingFunction,
				pointer: s.pointerEvents,
			};
		});
		expect(w.position).toBe("sticky");
		expect(w.top).toBe("0px");
		expect(w.zIndex).toBe("200");
		expect(w.pad).toBe(isMobile ? "0px" : "16px");
		expect(w.bg).toBe("rgba(0, 0, 0, 0)");
		expect(w.willChange).toBe("transform");
		expect(w.transProp).toBe("transform");
		expect(w.transDur).toBe(isMobile ? "0.2s" : "0.32s");
		expect(w.transTiming).toBe(TIMING);
		expect(w.pointer).toBe("auto");

		const e = await edge.evaluate((el) => {
			const s = getComputedStyle(el);
			return {
				position: s.position,
				top: s.top,
				left: s.left,
				right: s.right,
				height: s.height,
				zIndex: s.zIndex,
				pointer: s.pointerEvents,
				bg: s.backgroundColor,
			};
		});
		expect(e.position).toBe("fixed");
		expect(e.top).toBe("0px");
		expect(e.left).toBe("0px");
		expect(e.right).toBe("0px");
		expect(e.height).toBe(isMobile ? "24px" : "64px");
		expect(e.zIndex).toBe("199");
		expect(e.pointer).toBe("none");
		expect(e.bg).toBe("rgba(0, 0, 0, 0)");

		await page.addStyleTag({ content: "*{transition:none !important}" });
		const hidden = await wrapper.evaluate((el) => {
			const before = el.getBoundingClientRect().bottom;
			el.setAttribute("data-hidden", "true");
			const after = el.getBoundingClientRect().bottom;
			return { before, after, pointer: getComputedStyle(el).pointerEvents };
		});
		expect(hidden.before).toBeGreaterThan(0);
		expect(hidden.after).toBeLessThanOrEqual(1);
		expect(hidden.pointer).toBe("none");
	});

	test("a hidden bar is revealed from the top edge", async ({ page }) => {
		await gotoThemed(page, "/", "light");

		const wrapper = page.locator(".auto-nav");
		await expect(wrapper).toBeAttached();

		await page.evaluate(() => window.scrollTo(0, 1200));
		await expect(wrapper).toHaveAttribute("data-hidden", "true");

		const width = page.viewportSize()?.width ?? 1280;
		await page.mouse.move(Math.floor(width / 2), 2);
		await expect(wrapper).toHaveAttribute("data-hidden", "false");
	});
});
