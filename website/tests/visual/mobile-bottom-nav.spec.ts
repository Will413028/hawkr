import { expect, type Page, test } from "@playwright/test";
import type { Theme } from "./_helpers";

const THEMES: Theme[] = ["light", "dark"];

const THEME_STORAGE_KEY = "hk:theme";

async function gotoWithTheme(
	page: Page,
	url: string,
	theme: Theme,
): Promise<void> {
	await page.addInitScript(
		([key, value]) => {
			try {
				localStorage.setItem(key, value);
			} catch {}
		},
		[THEME_STORAGE_KEY, theme] as const,
	);
	await page.goto(url, { waitUntil: "domcontentloaded" });
	await page.evaluate(() => document.fonts.ready);
}

const BOTTOM_NAV_BREAKPOINT = 840;

const EXPECT = {
	light: {
		navBg: "rgb(245, 241, 232)",
		navBorder: "rgba(51, 76, 15, 0.14)",
		itemColor: "rgb(114, 121, 110)",
		activeColor: "rgb(16, 16, 16)",
		lensBg: "rgba(255, 255, 255, 0.72)",
		lensBorder: "rgba(255, 255, 255, 0.82)",
	},
	dark: {
		navBg: "rgba(38, 67, 52, 0.62)",
		navBorder: "rgba(245, 222, 165, 0.12)",
		itemColor: "rgba(223, 233, 217, 0.56)",
		activeColor: "rgb(245, 245, 245)",
		lensBg: "rgba(255, 255, 255, 0.14)",
		lensBorder: "rgba(255, 255, 255, 0.18)",
	},
} as const;

const LIGHT_SHADOW = "rgba(255, 255, 255, 0.72) 0px 1px 0px 0px inset";

test.describe("MobileBottomNav CSS → Tailwind — computed-style gate", {
	tag: ["@ui", "@live"],
}, () => {
	for (const theme of THEMES) {
		test(`structure + tokens (${theme})`, async ({ page, viewport }) => {
			test.skip(
				!viewport || viewport.width >= BOTTOM_NAV_BREAKPOINT,
				`mobile-only：底部導覽列在 ≥${BOTTOM_NAV_BREAKPOINT}px 是 display:none`,
			);

			await gotoWithTheme(page, "/", theme);

			const nav = page.getByRole("navigation", { name: "手機底部導覽" });
			await expect(nav).toBeVisible();

			const links = nav.getByRole("link");
			await expect(links).toHaveCount(5);

			const activeLink = nav.locator('a[aria-current="page"]');
			await expect(activeLink).toHaveCount(1);
			const inactiveLink = nav.locator('a:not([aria-current="page"])').first();
			await expect(inactiveLink).toBeVisible();

			const exp = EXPECT[theme];

			const cont = await nav.evaluate((el) => {
				const s = getComputedStyle(el);
				return {
					display: s.display,
					position: s.position,
					bottom: s.bottom,
					left: s.left,
					right: s.right,
					zIndex: s.zIndex,
					tracks: s.gridTemplateColumns.split(" ").length,
					gap: s.columnGap,
					pad: s.paddingTop,
					radius: s.borderTopLeftRadius,
					bw: s.borderTopWidth,
					border: s.borderTopColor,
					bg: s.backgroundColor,
					backgroundImage: s.backgroundImage,
					shadow: s.boxShadow,
					backdrop: s.backdropFilter,
				};
			});
			expect(cont.display).toBe("grid");
			expect(cont.position).toBe("fixed");
			expect(cont.bottom).toBe("10px");
			expect(cont.left).toBe("10px");
			expect(cont.right).toBe("10px");
			expect(cont.zIndex).toBe("200");
			expect(cont.tracks).toBe(5);
			expect(cont.gap).toBe("2px");
			expect(cont.pad).toBe("8px");
			expect(cont.radius).toBe("26px");
			expect(cont.bw).toBe("1px");
			expect(cont.border).toBe(exp.navBorder);
			expect(cont.bg).toBe(exp.navBg);
			expect(cont.backgroundImage).toBe("none");
			expect(cont.backdrop).toBe("none");
			if (theme === "light") expect(cont.shadow).toContain(LIGHT_SHADOW);

			const item = await inactiveLink.evaluate((el) => {
				const s = getComputedStyle(el);
				return {
					display: s.display,
					alignItems: s.alignItems,
					justifyItems: s.justifyItems,
					gap: s.columnGap,
					minH: s.minHeight,
					radius: s.borderTopLeftRadius,
					fs: s.fontSize,
					fw: s.fontWeight,
					deco: s.textDecorationLine,
					touch: s.touchAction,
					color: s.color,
				};
			});
			expect(item.display).toBe("grid");
			expect(item.alignItems).toBe("center");
			expect(item.justifyItems).toBe("center");
			expect(item.gap).toBe("3px");
			expect(item.minH).toBe("48px");
			expect(item.radius).toBe("16px");
			expect(item.fs).toBe("11px");
			expect(item.fw).toBe("800");
			expect(item.deco).toBe("none");
			expect(item.touch).toBe("manipulation");
			expect(item.color).toBe(exp.itemColor);

			const activeIndicator = nav.locator(
				'[data-mobile-nav-active-indicator="true"]',
			);
			await expect(activeIndicator).toHaveCount(1);
			const [activeColor, lens] = await Promise.all([
				activeLink.evaluate((el) => getComputedStyle(el).color),
				activeIndicator.evaluate((el) => {
					const s = getComputedStyle(el);
					return {
						backgroundColor: s.backgroundColor,
						backgroundImage: s.backgroundImage,
						backdrop: s.backdropFilter,
						borderColor: s.borderTopColor,
						borderRadius: s.borderTopLeftRadius,
					};
				}),
			]);
			expect(activeColor).toBe(exp.activeColor);
			expect(lens.backgroundColor).toBe(exp.lensBg);
			expect(lens.backgroundImage).toBe("none");
			expect(lens.backdrop).toContain("blur(10px)");
			expect(lens.backdrop).toContain("saturate(1.15)");
			expect(lens.borderColor).toBe(exp.lensBorder);
			expect(lens.borderRadius).toBe("16px");

			const icon = await inactiveLink
				.locator("span")
				.first()
				.evaluate((el) => {
					const s = getComputedStyle(el);
					return {
						display: s.display,
						w: s.width,
						h: s.height,
						overflow: s.overflow,
						lh: s.lineHeight,
					};
				});
			expect(icon.display).toBe("grid");
			expect(icon.w).toBe("30px");
			expect(icon.h).toBe("30px");
			expect(icon.overflow).toBe("hidden");
			expect(icon.lh).toBe("0px");
		});
	}
});
