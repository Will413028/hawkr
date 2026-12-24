// @vitest-environment jsdom

import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

vi.mock("@/lib/intl/navigation", () => ({ usePathname: () => "/" }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: vi.fn(), prefetch: vi.fn() }),
}));
vi.mock("@/lib/navigation/main-nav-prefetch", () => ({
	cancelMainNavPointerIntent: vi.fn(),
	prefetchMainNavOnIntent: vi.fn(),
}));
vi.mock("@/components/shared/AutoHideNavShell", () => ({
	useNavPin: () => undefined,
}));
vi.mock("@/components/shared/Link", async () => {
	const ReactModule = await import("react");
	return {
		default: ({
			prefetch: _prefetch,
			...props
		}: React.AnchorHTMLAttributes<HTMLAnchorElement> & {
			prefetch?: boolean;
		}) => ReactModule.createElement("a", props),
	};
});
vi.mock("./MegaMenuPanel", () => ({ default: () => null }));

import MegaMenu from "./MegaMenu";

const items = ["動態", "市集"].map((label) => ({
	label,
	href: `/${label}`,
	panel: { columns: [] },
})) as unknown as React.ComponentProps<typeof MegaMenu>["items"];

function open(coarse: boolean) {
	vi.stubGlobal("matchMedia", () => ({
		matches: coarse,
		addEventListener: () => {},
		removeEventListener: () => {},
	}));
	render(React.createElement(MegaMenu, { items, triggerClassName: () => "" }));
	return {
		feed: screen.getByRole("link", { name: "動態" }),
		market: screen.getByRole("link", { name: "市集" }),
	};
}

function move(from: Element, to: Element) {
	fireEvent.mouseOut(from, { relatedTarget: to });
	fireEvent.mouseOver(to, { relatedTarget: from });
}

const wait = (ms: number) => act(() => void vi.advanceTimersByTime(ms));
const expanded = (link: Element) => link.getAttribute("aria-expanded");

beforeEach(() => {
	vi.useFakeTimers();
});
afterEach(() => {
	cleanup();
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

it("a tap whose click arrives late still leaves the menu open", () => {
	const { market } = open(true);
	fireEvent.mouseOver(market);
	wait(1000);
	expect(expanded(market)).toBe("false");
	expect(fireEvent.click(market)).toBe(false);
	wait(1000);
	expect(expanded(market)).toBe("true");
});

it("a mouse opens on hover and its click follows the link", () => {
	const { market } = open(false);
	move(document.body, market);
	expect(expanded(market)).toBe("false");
	wait(1000);
	expect(expanded(market)).toBe("true");
	expect(fireEvent.click(market)).toBe(true);
});

it("the menu closes after the mouse leaves the panel", () => {
	const { feed } = open(false);
	move(document.body, feed);
	wait(1000);
	const panel = document.querySelector("section > div");
	if (!panel) throw new Error("panel is missing");
	move(feed, panel);
	wait(1000);
	expect(expanded(feed)).toBe("true");
	move(panel, document.body);
	wait(1000);
	expect(expanded(feed)).toBe("false");
});

it("a mouse moving from the open panel to another trigger switches the menu", () => {
	const { feed, market } = open(false);
	move(document.body, feed);
	wait(1000);
	const panel = document.querySelector("section > div");
	if (!panel) throw new Error("panel is missing");
	move(feed, panel);
	move(panel, market);
	wait(1000);
	expect(expanded(feed)).toBe("false");
	expect(expanded(market)).toBe("true");
});
