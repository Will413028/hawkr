// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import {
	DelegatedSessionProvider,
	useDelegatedSession,
} from "./DelegatedSessionContext";
import type { DelegatedSessionSummary } from "./session";

const navigate = vi.hoisted(() => vi.fn());
const current = vi.hoisted(() => vi.fn());
const end = vi.hoisted(() => vi.fn());

vi.mock("@/lib/navigation/document-location", () => ({
	commitDocumentNavigation: navigate,
}));
vi.mock("./session-client", async (original) => ({
	...(await original<typeof import("./session-client")>()),
	fetchDelegatedSessionCurrent: current,
	endDelegatedSession: end,
}));

afterEach(() => {
	document.body.replaceChildren();
	window.sessionStorage.clear();
});

it("returns to the store's page even when the session cache is already gone", async () => {
	(
		globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
	).IS_REACT_ACT_ENVIRONMENT = true;
	const summary = {
		sessionId: "0196a2b0-0000-7000-8000-000000000001",
		displayCode: "OPS-77",
		target: { storeId: "10", storeName: "s" },
		actor: { adminId: "1", displayName: "a" },
		capabilities: [],
		issuedAt: new Date(Date.now() - 1000).toISOString(),
		expiresAt: new Date(Date.now() + 600_000).toISOString(),
		status: "active",
		revision: 1,
	} as unknown as DelegatedSessionSummary;
	current.mockResolvedValue(summary);
	let finishEnd = () => {};
	end.mockReturnValue(
		new Promise<void>((resolve) => {
			finishEnd = resolve;
		}),
	);
	let session: ReturnType<typeof useDelegatedSession> | undefined;
	function Probe() {
		session = useDelegatedSession();
		return null;
	}
	const client = new QueryClient();
	const root = createRoot(
		document.body.appendChild(document.createElement("div")),
	);
	await act(async () => {
		root.render(
			createElement(
				QueryClientProvider,
				{ client },
				createElement(DelegatedSessionProvider, {
					sessionId: "0196a2b0-0000-7000-8000-000000000001",
					admOrigin: "https://admin.example",
					children: createElement(Probe),
				}),
			),
		);
	});
	await act(async () => {
		await vi.waitFor(() =>
			expect(
				client.getQueryState([
					"delegated",
					"session",
					"0196a2b0-0000-7000-8000-000000000001",
				])?.status,
			).toBe("success"),
		);
	});
	expect(session?.summary?.sessionId).toBe(
		"0196a2b0-0000-7000-8000-000000000001",
	);

	current.mockReturnValue(new Promise(() => undefined));
	await act(async () => {
		session?.endSession();
	});
	await vi.waitFor(() => expect(end).toHaveBeenCalled());
	await act(async () => {
		await new Promise((resolve) => setTimeout(resolve, 1_100));
	});
	expect(session?.summary).toBeNull();
	await act(async () => {
		finishEnd();
	});

	await vi.waitFor(() =>
		expect(navigate).toHaveBeenCalledWith(
			"https://admin.example/admin/merchants/10",
		),
	);
	act(() => root.unmount());
});

it("does not return to the store of another session left in the cache", async () => {
	(
		globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
	).IS_REACT_ACT_ENVIRONMENT = true;
	current.mockReset();
	current.mockReturnValue(new Promise(() => undefined));
	const client = new QueryClient();
	client.setQueryData(
		["delegated", "session", "0196a2b0-0000-7000-8000-000000000001"],
		{
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			displayCode: "OPS-77",
			target: { storeId: "10", storeName: "s" },
			actor: { adminId: "1", displayName: "a" },
			capabilities: [],
			issuedAt: new Date(Date.now() - 1000).toISOString(),
			expiresAt: new Date(Date.now() + 600_000).toISOString(),
			status: "active",
			revision: 1,
		},
	);
	const seen: (string | undefined)[] = [];
	function Probe() {
		seen.push(useDelegatedSession().returnUrl);
		return null;
	}
	const root = createRoot(
		document.body.appendChild(document.createElement("div")),
	);
	await act(async () => {
		root.render(
			createElement(
				QueryClientProvider,
				{ client },
				createElement(DelegatedSessionProvider, {
					sessionId: "0196a2b0-0000-7000-8000-000000000002",
					admOrigin: "https://admin.example",
					children: createElement(Probe),
				}),
			),
		);
	});

	expect(seen.length).toBeGreaterThan(0);
	expect(seen).not.toContain("https://admin.example/admin/merchants/10");
	act(() => root.unmount());
});

it("never shows the previous session's data under another session's address", async () => {
	(
		globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
	).IS_REACT_ACT_ENVIRONMENT = true;
	const first = "0196a2b0-0000-7000-8000-000000000001";
	const second = "0196a2b0-0000-7000-8000-000000000002";
	current.mockReset();
	current.mockImplementation((sessionId: string) =>
		sessionId === first
			? Promise.resolve({
					sessionId: first,
					displayCode: "OPS-77",
					target: { storeId: "10", storeName: "s" },
					actor: { adminId: "1", displayName: "a" },
					capabilities: [],
					issuedAt: new Date(Date.now() - 1000).toISOString(),
					expiresAt: new Date(Date.now() + 600_000).toISOString(),
					status: "active",
					revision: 1,
				})
			: new Promise(() => undefined),
	);
	const client = new QueryClient();
	let session: ReturnType<typeof useDelegatedSession> | undefined;
	function Probe() {
		session = useDelegatedSession();
		return null;
	}
	const root = createRoot(
		document.body.appendChild(document.createElement("div")),
	);
	const show = (sessionId: string) =>
		act(async () => {
			root.render(
				createElement(
					QueryClientProvider,
					{ client },
					createElement(DelegatedSessionProvider, {
						sessionId,
						admOrigin: "https://admin.example",
						children: createElement(Probe),
					}),
				),
			);
		});
	await show(first);
	await act(async () => {
		await vi.waitFor(() => expect(session?.summary?.sessionId).toBe(first));
	});

	await show(second);

	expect(current.mock.calls.map(([sessionId]) => sessionId)).toContain(second);
	expect(session?.summary).toBeNull();
	act(() => root.unmount());
});
