import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, type Page, test } from "@playwright/test";
import { mockMyStore, setupGatewayMocks } from "../e2e/helpers/mock-gateway";
import type { Theme } from "./_helpers";

const baseline = JSON.parse(
	readFileSync(
		fileURLToPath(new URL("./seller-header.baseline.json", import.meta.url)),
		"utf8",
	),
) as Record<
	string,
	{
		base: Record<string, Record<string, string> | null>;
		hover: Record<string, Record<string, string>>;
	}
>;

const THEME_STORAGE_KEY = "hk:theme";
const ACTIVE_ROLE_KEY = "hkui:auth:active-role";

async function gotoSellerHeader(
	page: Page,
	theme: Theme,
	baseURL: string,
): Promise<void> {
	await setupGatewayMocks(page, {
		identity: { accountId: "1", roles: ["seller"] },
		session: "identity",
	});
	await mockMyStore(page, { id: "1", storeName: "測試商店" });
	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript(
		([themeKey, themeVal, roleKey, roleVal, loaderKey]) => {
			try {
				localStorage.setItem(themeKey, themeVal);
				localStorage.setItem(roleKey, roleVal);
				sessionStorage.setItem(loaderKey, "1");
			} catch {}
		},
		[
			THEME_STORAGE_KEY,
			theme,
			ACTIVE_ROLE_KEY,
			"seller",
			"hawkr:initial-loader-seen",
		] as const,
	);
	await page.goto("/seller-center/dashboard", {
		waitUntil: "domcontentloaded",
	});
	await page.locator(".seller-header").first().waitFor({ state: "attached" });
	await page.locator(".seller-shell").first().waitFor({ state: "attached" });
	await page.evaluate(() => document.fonts.ready);
}

const VIEWPORTS = [
	{ label: "desktop-1440", width: 1440, height: 900 },
	{ label: "tablet-900", width: 900, height: 900 },
] as const;

const THEMES: Theme[] = ["light", "dark"];

async function readEl(
	page: Page,
	selector: string,
	props: string[],
): Promise<Record<string, string> | null> {
	const loc = page.locator(selector).first();
	if ((await loc.count()) === 0) return null;
	return loc.evaluate((el, ps) => {
		const s = getComputedStyle(el as Element);
		const out: Record<string, string> = {};
		for (const p of ps) out[p] = s.getPropertyValue(p) || (s as never)[p];
		return out;
	}, props);
}

const HOST = [
	"position",
	"display",
	"width",
	"height",
	"background-color",
	"padding",
];
const INNER = [
	"display",
	"align-items",
	"column-gap",
	"max-width",
	"height",
	"min-height",
	"margin-left",
	"margin-right",
	"padding",
	"background-color",
	"border-top-width",
	"border-top-color",
	"border-radius",
	"box-shadow",
	"backdrop-filter",
	"color",
];
const BRAND = [
	"display",
	"align-items",
	"column-gap",
	"color",
	"text-decoration-line",
];
const NAV = ["display", "align-items", "column-gap"];
const NAVITEM = [
	"position",
	"display",
	"align-items",
	"justify-content",
	"min-height",
	"padding",
	"border-radius",
	"color",
	"font-size",
	"font-weight",
	"text-decoration-line",
	"white-space",
	"background-color",
];
const ACTIONS = [
	"display",
	"align-items",
	"justify-content",
	"column-gap",
	"margin-left",
];
const CTA = [
	"display",
	"align-items",
	"column-gap",
	"height",
	"padding",
	"border-radius",
	"background-color",
	"color",
	"font-size",
	"font-weight",
	"text-decoration-line",
	"white-space",
	"box-shadow",
];
const ICONBTN = [
	"display",
	"width",
	"height",
	"align-items",
	"justify-items",
	"border-top-width",
	"border-radius",
	"background-color",
	"color",
];
const LOCKUP = ["width", "height"];
const AVATAR = [
	"display",
	"width",
	"height",
	"align-items",
	"justify-items",
	"border-top-width",
	"border-top-color",
	"border-radius",
	"background-color",
	"color",
	"box-shadow",
];

test(
	"seller header computed styles unchanged by Tailwind migration",
	{ tag: ["@ui"] },
	async ({ page, baseURL }, testInfo) => {
		test.skip(
			testInfo.project.name !== "chromium",
			"hover-state gate is mouse-only; chromium covers it",
		);
		test.setTimeout(180_000);
		const origin = baseURL ?? "http://localhost:3000";
		const capture = !!process.env.CAPTURE;
		const captured: Record<string, unknown> = {};
		for (const vp of VIEWPORTS) {
			await page.setViewportSize({ width: vp.width, height: vp.height });
			for (const theme of THEMES) {
				await gotoSellerHeader(page, theme, origin);
				await page.addStyleTag({
					content:
						"html{overflow-y:hidden!important;scrollbar-gutter:auto!important}*{transition:none!important;animation:none!important}",
				});
				const key = `${vp.label}__${theme}`;
				const base = {
					header: await readEl(page, ".seller-header", HOST),
					inner: await readEl(page, ".seller-header__inner", INNER),
					brand: await readEl(page, ".seller-header__brand", BRAND),
					nav: await readEl(page, ".seller-header__nav", NAV),
					navItemActive: await readEl(
						page,
						".seller-header__nav-item.is-active",
						NAVITEM,
					),
					navItemPlain: await readEl(
						page,
						".seller-header__nav-item:not(.is-active)",
						NAVITEM,
					),
					actions: await readEl(page, ".seller-header__actions", ACTIONS),
					cta: await readEl(page, ".seller-header__cta", CTA),
					iconBtn: await readEl(page, ".seller-header__icon-btn", ICONBTN),
					themeBtn: await readEl(page, ".seller-header__theme-btn", LOCKUP),
					avatar: await readEl(page, ".seller-header__avatar", AVATAR),
				};

				const hover: Record<string, unknown> = {};
				for (const [name, sel] of [
					["navItem", ".seller-header__nav-item:not(.is-active)"],
					["cta", ".seller-header__cta"],
					["iconBtn", ".seller-header__icon-btn"],
				] as const) {
					const loc = page.locator(sel).first();
					if ((await loc.count()) === 0) continue;
					if (await loc.isVisible()) await loc.hover().catch(() => {});
					hover[name] = await loc.evaluate((el) => {
						const s = getComputedStyle(el as Element);
						return {
							backgroundColor: s.backgroundColor,
							color: s.color,
							transform: s.transform,
						};
					});
					await page.mouse.move(0, 0);
				}

				if (capture) {
					captured[key] = { base, hover };
				} else {
					expect(base, `base @ ${key}`).toEqual(baseline[key].base);
					expect(hover, `hover @ ${key}`).toEqual(baseline[key].hover);
				}
			}
		}
		if (capture) {
			console.log(
				`\n@@SELLER_CAPTURE_START@@\n${JSON.stringify(captured, null, 2)}\n@@SELLER_CAPTURE_END@@\n`,
			);
		}
	},
);
