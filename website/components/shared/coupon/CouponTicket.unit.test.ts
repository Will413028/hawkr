// @vitest-environment jsdom

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import CouponTicket from "./CouponTicket";

afterEach(cleanup);

describe("CouponTicket percent label", () => {
	it.each([
		[95, "0.5 折"],
		[92, "0.8 折"],
		[99, "0.1 折"],
		[90, "1 折"],
		[15, "85 折"],
		[10, "9 折"],
		[9, "91 折"],
	])("%i percent off reads %s", (value, label) => {
		render(
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(CouponTicket, {
					coupon: {
						id: "c1",
						name: "券",
						type: "percent",
						kind: "percent",
						value,
						hasStore: false,
					},
				}),
			),
		);
		expect(screen.getByText(label)).toBeTruthy();
	});
});
