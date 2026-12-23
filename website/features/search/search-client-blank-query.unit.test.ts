/** @vitest-environment jsdom */

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, expect, it, vi } from "vitest";
import SearchClient from "./SearchClient";

const mocks = vi.hoisted(() => ({ params: new URLSearchParams() }));
vi.mock("@/lib/hooks/useUrlSearchParams", () => ({
	useUrlSearchParams: () => mocks.params,
}));
vi.mock("./components/SearchForm", () => ({ default: () => null }));
vi.mock("./components/SearchFreshnessBridge", () => ({ default: () => null }));
vi.mock("./components/SearchHashtagNav", () => ({ default: () => null }));
vi.mock("./components/SearchResultsClient", () => ({
	default: ({ query }: { query: string }) =>
		React.createElement("div", { "data-testid": "results" }, query),
}));

afterEach(cleanup);

function open(search: string) {
	mocks.params = new URLSearchParams(search);
	render(React.createElement(SearchClient, { landing: "landing" }));
}

it("shows the landing page instead of browsing everything for a blank query", () => {
	open("q=%20%20&sort=銷量");
	expect(screen.queryByTestId("results")).toBeNull();
	expect(screen.getByText("landing")).toBeDefined();
});

it("searches with the trimmed query", () => {
	open("q=%20apple%20");
	expect(screen.getByTestId("results").textContent).toBe("apple");
});
