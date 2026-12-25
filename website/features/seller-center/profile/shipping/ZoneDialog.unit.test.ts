/** @vitest-environment jsdom */

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { blankZone } from "./shippingProfileModel";
import ZoneDialog from "./ZoneDialog";

vi.mock("@/components/ui", async () => await import("@/tests/mocks/ui-fields"));
vi.mock(
	"@/components/ui/Dropdown",
	async () => await import("@/tests/mocks/ui-fields"),
);
vi.mock("@/components/ui/Dialog", () => ({
	Dialog: ({ children }: { children: React.ReactNode }) => children,
}));

afterEach(cleanup);

const mount = (regionCodes: string[]) =>
	render(
		React.createElement(ZoneDialog, {
			open: true,
			zone: blankZone(),
			options: [],
			regionCodes,
			otherMembers: [],
			serverErrors: {},
			rateServerErrors: () => ({}),
			onSave: () => {},
			onClose: () => {},
		}),
		{ wrapper: IntlTestWrapper },
	);

const countries = () =>
	[...(screen.getByLabelText("國家或地區") as HTMLSelectElement).options]
		.map((option) => option.value)
		.filter(Boolean);

describe("ZoneDialog countries", () => {
	it.each([[["TW"]], [["JP", "TW"]]])(
		"offers the countries the server enables: %s",
		(regionCodes) => {
			mount(regionCodes);
			expect(countries()).toEqual(regionCodes);
		},
	);
});
