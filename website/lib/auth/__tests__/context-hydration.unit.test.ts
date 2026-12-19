// @vitest-environment jsdom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";

const router = vi.hoisted(() => ({
	push: vi.fn(),
	replace: vi.fn(),
	refresh: vi.fn(),
}));

vi.mock("../../api/auth", () => ({
	logout: vi.fn(async () => {}),
	fetchSession: vi.fn(),
	SESSION_UNAVAILABLE: Symbol("session-unavailable"),
	LogoutRevokeFailedError: class extends Error {
		reason = "server";
	},
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => router,
}));
vi.mock("@sentry/nextjs", () => ({ captureMessage: vi.fn() }));
vi.mock("@/lib/feedback/toast", () => ({ toast: { error: vi.fn() } }));
vi.mock("@/lib/navigation/document-location", () => ({
	commitDocumentNavigation: vi.fn(),
}));

import { messagesFor } from "@/lib/intl/config";
import { AuthProvider, useAuth } from "../context";
import type { SessionState } from "../session-state";

(
	globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
).IS_REACT_ACT_ENVIRONMENT = true;

function Probe() {
	const { status } = useAuth();
	return React.createElement(
		"span",
		{ "data-probe": true },
		status === "signedIn" ? "member" : "pending",
	);
}

function tree(
	session: Promise<SessionState>,
	gate: { open: boolean; promise: Promise<void> },
) {
	function Late() {
		if (!gate.open) throw gate.promise;
		return React.createElement(Probe);
	}
	return React.createElement(
		QueryClientProvider,
		{ client: new QueryClient() },
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: React.createElement(AuthProvider, {
				session,
				children: React.createElement(
					React.Suspense,
					{ fallback: null },
					React.createElement(Late),
				),
			}),
		}),
	);
}

afterEach(() => {
	cleanup();
	document.body.innerHTML = "";
});

describe("a boundary that hydrates after the session has resolved", () => {
	it("matches the server HTML first and adopts the session afterwards", async () => {
		const pending = new Promise<SessionState>(() => {});
		const html = renderToString(
			tree(pending, { open: true, promise: Promise.resolve() }),
		);
		expect(html).toContain("pending");

		let release!: () => void;
		const gate = {
			open: false,
			promise: new Promise<void>((resolve) => {
				release = () => {
					gate.open = true;
					resolve();
				};
			}),
		};
		const container = document.createElement("div");
		container.innerHTML = html;
		document.body.append(container);

		const errors: unknown[] = [];
		await act(async () => {
			hydrateRoot(
				container,
				tree(
					Promise.resolve({
						status: "signedIn",
						identity: { accountId: "7", isSeller: false },
					}),
					gate,
				),
				{ onRecoverableError: (error) => errors.push(error) },
			);
		});
		await act(async () => {
			await new Promise<void>((done) => setTimeout(done, 0));
		});
		expect(
			container
				.querySelector("[data-auth-status]")
				?.getAttribute("data-auth-status"),
		).toBe("signedIn");
		expect(container.textContent).toBe("pending");

		await act(async () => {
			release();
			await new Promise<void>((done) => setTimeout(done, 0));
		});
		await act(async () => {
			await new Promise<void>((done) => setTimeout(done, 0));
		});

		expect(errors).toEqual([]);
		expect(container.textContent).toBe("member");
	});
});
