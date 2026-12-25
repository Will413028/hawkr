/** @vitest-environment jsdom */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { AddressFields } from "./AddressFields";

vi.mock("@/components/ui", async () => await import("@/tests/mocks/ui-fields"));

afterEach(cleanup);

type Props = React.ComponentProps<typeof AddressFields>;

function setup(props: Partial<Props> = {}) {
	const onChange = vi.fn();
	render(
		React.createElement(AddressFields, {
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			postalCode: "",
			onChange,
			...props,
		}),
		{ wrapper: IntlTestWrapper },
	);
	return onChange;
}

const JP = {
	regionCode: "JP",
	administrativeArea: "東京都",
	locality: "千代田区",
	postalCode: "100-0001",
};

describe("AddressFields", () => {
	it("shows no country selector for a single enabled country", () => {
		setup({ enabledRegionCodes: ["TW"] });
		expect(screen.queryByLabelText("國家或地區")).toBeNull();
		expect(screen.getByLabelText("縣市")).toBeTruthy();
		expect(screen.getByLabelText("鄉鎮市區")).toBeTruthy();
		expect(screen.queryByLabelText("郵遞區號")).toBeNull();
	});

	it("offers the enabled country when the current one is not enabled", () => {
		setup({ ...JP, enabledRegionCodes: ["TW"] });
		const select = screen.getByLabelText("國家或地區") as HTMLSelectElement;
		expect([...select.options].map((o) => o.value)).toEqual(["", "TW", "JP"]);
	});

	it("clears the area when the country changes", () => {
		const onChange = setup({ enabledRegionCodes: ["TW", "JP"] });
		fireEvent.change(screen.getByLabelText("國家或地區"), {
			target: { value: "JP" },
		});
		expect(onChange).toHaveBeenCalledWith({
			regionCode: "JP",
			administrativeArea: "",
			locality: "",
			postalCode: "",
		});
	});

	it("keeps a country that is no longer enabled selectable", () => {
		setup({ ...JP, enabledRegionCodes: ["TW", "US"] });
		const select = screen.getByLabelText("國家或地區") as HTMLSelectElement;
		expect(select.value).toBe("JP");
		expect([...select.options].map((o) => o.value)).toEqual([
			"",
			"TW",
			"US",
			"JP",
		]);
	});

	it("takes three optional text fields for a country without a dataset", () => {
		const onChange = setup({ ...JP, enabledRegionCodes: ["TW"] });
		for (const [label, value, max] of [
			["州／省／行政區", "東京都", 100],
			["城市", "千代田区", 100],
			["郵遞區號", "100-0001", 16],
		] as const) {
			const input = screen.getByLabelText(label) as HTMLInputElement;
			expect(input.value).toBe(value);
			expect(input.maxLength).toBe(max);
			expect(input.required).toBe(false);
		}
		fireEvent.change(screen.getByLabelText("城市"), {
			target: { value: "港区" },
		});
		expect(onChange).toHaveBeenCalledWith({ ...JP, locality: "港区" });
	});

	it("locks the area but leaves the postal code editable", () => {
		setup({ ...JP, areaLocked: true });
		expect(screen.getByLabelText("城市")).toHaveProperty("disabled", true);
		expect(screen.getByLabelText("郵遞區號")).toHaveProperty("disabled", false);
	});

	it("omits the postal code for a caller that has none", () => {
		setup({ ...JP, postalCode: undefined });
		expect(screen.queryByLabelText("郵遞區號")).toBeNull();
	});
});
