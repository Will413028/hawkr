import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { describe, expect, it } from "vitest";
import type { ScopeCapability } from "@/lib/seller-data/scope";
import { productRoutes } from "./productRoutes";

const BASE = "/adm/0196a2b0-0000-7000-8000-000000000001";

describe("product routes", () => {
	it("links the owner to the seller-center editor and has no per-product preview route", () => {
		const routes = productRoutes({
			workspaceBase: "/seller-center",
			hasCapability: () => true,
		});
		expect(routes.newHref).toBe("/seller-center/products/new");
		expect(routes.editHref("p 1")).toBe("/seller-center/products/p%201/edit");
		expect(routes.previewHref).toBeNull();
	});

	it("links a delegated workspace to its editor and preview pages", () => {
		const routes = productRoutes({
			workspaceBase: BASE,
			hasCapability: (c: ScopeCapability) => c === Capability.PRODUCTS_READ,
		});
		expect(routes.newHref).toBe(`${BASE}/products/new`);
		expect(routes.editHref("p1")).toBe(`${BASE}/products/p1/edit`);
		expect(routes.previewHref?.("p1")).toBe(`${BASE}/products/p1/preview`);
	});

	it("offers no preview route without the read capability", () => {
		const routes = productRoutes({
			workspaceBase: BASE,
			hasCapability: () => false,
		});
		expect(routes.previewHref).toBeNull();
	});
});
