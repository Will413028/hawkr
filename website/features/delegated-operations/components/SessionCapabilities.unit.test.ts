// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, expect, it } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import SessionCapabilities from "./SessionCapabilities";

afterEach(cleanup);

it("shows the count and lists the capabilities by area on demand", async () => {
	render(
		React.createElement(SessionCapabilities, {
			capabilities: ["orders.read", "orders.fulfill", "media.upload"],
		}),
		{ wrapper: IntlTestWrapper },
	);
	expect(screen.queryByText("查看訂單")).toBeNull();
	fireEvent.click(screen.getByRole("button", { name: "權限 3 項" }));
	const dialog = await screen.findByRole("dialog", { name: "本次代行的權限" });
	for (const text of ["訂單", "查看訂單", "出貨", "檔案", "上傳檔案"])
		expect(dialog.textContent).toContain(text);
	expect(dialog.textContent).not.toContain("商品");
});
