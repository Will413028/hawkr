import { describe, expect, it } from "vitest";
import {
	closedOrderDrawerState,
	effectiveDetailOrderNo,
	focusOrderNoFromSearch,
} from "./orderDrawerState";

describe("order drawer state on tab change", () => {
	it("keeps a focus-opened drawer open until the tab changes", () => {
		const opened = { detailOrderNo: null, dismissedFocusOrderNo: null };
		expect(effectiveDetailOrderNo(opened, "A1")).toBe("A1");
	});

	it("closes a focus-opened drawer after a tab change while focus stays in the URL", () => {
		const closed = closedOrderDrawerState("A1");
		expect(effectiveDetailOrderNo(closed, "A1")).toBeNull();
	});

	it("closes a manually opened drawer after a tab change", () => {
		const closed = closedOrderDrawerState(null);
		expect(effectiveDetailOrderNo(closed, null)).toBeNull();
	});

	it("lets a different focus order open again", () => {
		const closed = closedOrderDrawerState("A1");
		expect(effectiveDetailOrderNo(closed, "B2")).toBe("B2");
	});

	it("reads the focus order number from a location search string", () => {
		expect(focusOrderNoFromSearch("?tab=completed&focus=%20A1%20")).toBe("A1");
		expect(focusOrderNoFromSearch("?tab=completed")).toBeNull();
	});
});
