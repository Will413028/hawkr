import { describe, expect, it } from "vitest";
import { productRoutes } from "./productRoutes";

describe("product routes", () => {
	it("links the owner to the seller-center editor and has no per-product preview route", () => {
		const routes = productRoutes(null);
		expect(routes.newHref).toBe("/seller-center/products/new");
		expect(routes.editHref("p 1")).toBe("/seller-center/products/p%201/edit");
		expect(routes.previewHref).toBeNull();
	});

	it("links a delegated workspace to its editor and preview pages", () => {
		const routes = productRoutes("/adm/0196a2b0-0000-7000-8000-000000000001");
		expect(routes.newHref).toBe(
			"/adm/0196a2b0-0000-7000-8000-000000000001/products/new",
		);
		expect(routes.editHref("p1")).toBe(
			"/adm/0196a2b0-0000-7000-8000-000000000001/products/p1/edit",
		);
		expect(routes.previewHref?.("p1")).toBe(
			"/adm/0196a2b0-0000-7000-8000-000000000001/products/p1/preview",
		);
	});
});
