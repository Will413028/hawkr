/** @vitest-environment jsdom */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import DeliveryAreaPicker from "./DeliveryAreaPicker";

const mocks = vi.hoisted(() => ({ enabledRegionCodes: [] as string[] }));

vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({
		addresses: [],
		enabledRegionCodes: mocks.enabledRegionCodes,
		loading: false,
	}),
}));
vi.mock("@/components/ui", async () => await import("@/tests/mocks/ui-fields"));

afterEach(cleanup);

const mount = (onPick: () => void) =>
	render(
		React.createElement(DeliveryAreaPicker, {
			pending: false,
			returnPath: "/x",
			onPick,
		}),
		{ wrapper: IntlTestWrapper },
	);

describe("DeliveryAreaPicker", () => {
	it("needs both the county and the town in Taiwan", () => {
		mocks.enabledRegionCodes = ["TW"];
		const onPick = vi.fn();
		mount(onPick);
		const confirm = screen.getByRole("button", { name: "確認地區" });
		expect(confirm).toHaveProperty("disabled", true);
		fireEvent.change(screen.getByLabelText("縣市"), {
			target: { value: "63000" },
		});
		fireEvent.change(screen.getByLabelText("鄉鎮市區"), {
			target: { value: "63000050" },
		});
		fireEvent.click(confirm);
		expect(onPick).toHaveBeenCalledWith(
			{
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000050",
			},
			"臺北市中正區",
		);
	});

	it("needs a city for a country without a dataset", () => {
		mocks.enabledRegionCodes = ["JP"];
		mount(vi.fn());
		const confirm = screen.getByRole("button", { name: "確認地區" });
		expect(confirm).toHaveProperty("disabled", true);
		fireEvent.change(screen.getByLabelText("州／省／行政區"), {
			target: { value: "東京都" },
		});
		fireEvent.change(screen.getByLabelText("城市"), {
			target: { value: "  " },
		});
		expect(confirm).toHaveProperty("disabled", true);
		fireEvent.change(screen.getByLabelText("城市"), {
			target: { value: "千代田区" },
		});
		expect(confirm).toHaveProperty("disabled", false);
	});

	it("hands over typed text for a country without a dataset", () => {
		mocks.enabledRegionCodes = ["JP"];
		const onPick = vi.fn();
		mount(onPick);
		expect(screen.queryByLabelText("郵遞區號")).toBeNull();
		fireEvent.change(screen.getByLabelText("城市"), {
			target: { value: "千代田区" },
		});
		fireEvent.click(screen.getByRole("button", { name: "確認地區" }));
		expect(onPick).toHaveBeenCalledWith(
			{ regionCode: "JP", administrativeArea: "", locality: "千代田区" },
			"千代田区, 日本",
		);
	});
});
