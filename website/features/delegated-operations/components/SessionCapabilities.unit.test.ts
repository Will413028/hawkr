// @vitest-environment jsdom

import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, expect, it } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import SessionCapabilities from "./SessionCapabilities";

afterEach(cleanup);

it("shows the count and lists the capabilities by area on demand", async () => {
	render(
		React.createElement(SessionCapabilities, {
			capabilities: [
				Capability.ORDERS_READ,
				Capability.ORDERS_FULFILL,
				Capability.MEDIA_UPLOAD,
			],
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
