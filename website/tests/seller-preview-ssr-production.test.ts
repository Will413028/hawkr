import assert from "node:assert/strict";
import { type ChildProcessWithoutNullStreams, spawn } from "node:child_process";
import { once } from "node:events";
import { access } from "node:fs/promises";
import { createServer, type Server } from "node:http";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { chromium, type Page } from "@playwright/test";
import { hermeticEnv } from "./helpers/hermetic-env";
import { isLoopbackHost } from "./setup/loopback.mjs";

const RUN_SMOKE = process.env.RUN_SELLER_PREVIEW_SSR_SMOKE === "1";
const CONFIGURED_API_BASE =
	process.env.SELLER_PREVIEW_SSR_API_BASE_URL?.replace(/\/$/, "");
const CONFIGURED_SELLER_ID = process.env.SELLER_PREVIEW_SSR_SELLER_ID;
const ERROR_SHELL =
	/Application error|Internal Server Error|NEXT_NOT_FOUND|This page could not be found|糟糕，火箭偏離了航道|暫時迷航|這頁不在貨架上/i;

interface RouteExpectation {
	suffix: string;
	marker: string;
}

const ROUTES: RouteExpectation[] = [
	{ suffix: "", marker: "此賣家目前沒有商品" },
	{ suffix: "/posts", marker: "還沒有貼文" },
	{ suffix: "/messages", marker: "暫無留言" },
	{ suffix: "/reviews", marker: "0 則評價" },
];

function listen(server: Server, port = 0): Promise<number> {
	return new Promise((resolve, reject) => {
		server.once("error", reject);
		server.listen(port, "127.0.0.1", () => {
			server.off("error", reject);
			const address = server.address();
			assert(address && typeof address === "object");
			resolve(address.port);
		});
	});
}

async function close(server: Server): Promise<void> {
	if (!server.listening) return;
	server.close();
	await once(server, "close");
}

async function reservePort(): Promise<number> {
	const probe = createServer();
	const port = await listen(probe);
	await close(probe);
	return port;
}

function jsonResponse(data: unknown): string {
	return JSON.stringify({ code: 0, data });
}

function startApiStub(sellerId: string): Server {
	return createServer((request, response) => {
		const url = new URL(request.url ?? "/", "http://127.0.0.1");

		const sellerRoot = `/api/v1/public/sellers/${sellerId}`;
		let data: unknown;
		switch (url.pathname) {
			case sellerRoot:
				data = {
					storeId: sellerId,
					name: "SSR Stub 商店",
					storeName: "SSR Stub 商店",
					description: "Deterministic seller preview fixture",
					location: "臺灣",
				};
				break;
			case `${sellerRoot}/stats`:
				data = { storeId: sellerId, followers: 7 };
				break;
			case `${sellerRoot}/products`:
				data = { records: [], total: 0, totalPages: 0 };
				break;
			case `${sellerRoot}/posts`:
				data = { records: [], total: 0, page: 1, pageSize: 12 };
				break;
			case `${sellerRoot}/forum`:
				data = { records: [], total: 0, page: 1, pageSize: 20 };
				break;
			case "/api/v1/public/categories/tree":
				data = [];
				break;
			default:
				data = { records: [], total: 0, totalPages: 0 };
		}

		response.writeHead(200, {
			"content-type": "application/json; charset=utf-8",
			"cache-control": "no-store",
		});
		response.end(jsonResponse(data));
	});
}

function browserStubPayload(pathname: string, sellerId: string): unknown {
	if (pathname.endsWith("/app/auth/session")) {
		return { accountId: 2, accountType: 2, loginRole: 0 };
	}
	return { records: [], total: 0, totalPages: 0 };
}

async function installBrowserApiStub(
	page: Page,
	appOrigin: string,
	sellerId: string,
	seenRequests: string[],
) {
	await page.route("**/api/v1/**", async (route) => {
		const request = route.request();
		const pathname = new URL(request.url()).pathname;
		seenRequests.push(pathname);
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			headers: {
				"access-control-allow-credentials": "true",
				"access-control-allow-origin": appOrigin,
			},
			body: jsonResponse(browserStubPayload(pathname, sellerId)),
		});
	});
	await page.route(/SocialAppService\/ListMyPosts(?:\?|$)/, async (route) => {
		seenRequests.push("SocialAppService/ListMyPosts");
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			headers: {
				"access-control-allow-credentials": "true",
				"access-control-allow-origin": appOrigin,
			},
			body: JSON.stringify({ posts: [] }),
		});
	});
	await page.route(
		/SellerCatalogAppService\/ListMyProducts(?:\?|$)/,
		async (route) => {
			seenRequests.push("SellerCatalogAppService/ListMyProducts");
			await route.fulfill({
				status: 200,
				contentType: "application/json",
				headers: {
					"access-control-allow-credentials": "true",
					"access-control-allow-origin": appOrigin,
				},
				body: JSON.stringify({ products: [], nextPageToken: "" }),
			});
		},
	);
	for (const [method, body] of [
		["ListStoreReviews", { reviews: [], nextPageToken: "" }],
		["GetStoreReviewStats", { count: 0, average: 0, distribution: [] }],
	] as const) {
		await page.route(
			new RegExp(`ReviewPublicService/${method}(?:\\?|$)`),
			async (route) => {
				seenRequests.push(`ReviewPublicService/${method}`);
				await route.fulfill({
					status: 200,
					contentType: "application/json",
					headers: {
						"access-control-allow-credentials": "true",
						"access-control-allow-origin": appOrigin,
					},
					body: JSON.stringify(body),
				});
			},
		);
	}
	await page.route(/SellerAppService\/GetMyStore(?:\?|$)/, async (route) => {
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			headers: {
				"access-control-allow-credentials": "true",
				"access-control-allow-origin": appOrigin,
			},
			body: JSON.stringify({
				store: {
					id: sellerId,
					storeName: "SSR Stub 商店",
					onboardingCompleted: true,
					status: "STORE_STATUS_ACTIVE",
					etag: "e1",
				},
				capabilities: [
					{ capability: "SELLER_CAPABILITY_PUBLIC_LISTING", active: true },
				],
			}),
		});
	});
}

interface ReadonlyProbe {
	insidePrevented: boolean | null;
	outsidePrevented: boolean | null;
}

async function probeReadonlyBoundary(page: Page): Promise<ReadonlyProbe> {
	return page.evaluate(() => {
		const boundary = document.querySelector(
			'[data-storefront-preview-readonly="true"]',
		);
		const outside = document.querySelector("main.page-content");
		if (!boundary || !outside) {
			return { insidePrevented: null, outsidePrevented: null };
		}
		const clickProbe = (parent: Element): boolean => {
			const button = document.createElement("button");
			button.type = "button";
			button.textContent = "readonly probe";
			parent.appendChild(button);
			const delivered = button.dispatchEvent(
				new MouseEvent("click", { bubbles: true, cancelable: true }),
			);
			button.remove();
			return !delivered;
		};
		return {
			insidePrevented: clickProbe(boundary),
			outsidePrevented: clickProbe(outside),
		};
	});
}

async function waitAttachedOrExplain(
	page: Page,
	selector: string,
	runtimeIssues: string[],
	pathname: string,
) {
	try {
		await page
			.locator(selector)
			.waitFor({ state: "attached", timeout: 15_000 });
	} catch (error) {
		const rendered = await page
			.locator("main.page-content")
			.innerText()
			.catch(() => "<main.page-content unavailable>");
		throw new Error(
			`${pathname} never attached ${selector}\nruntimeIssues:\n${
				runtimeIssues.join("\n") || "<none>"
			}\nmain.page-content text:\n${rendered.slice(0, 1_000)}`,
			{ cause: error },
		);
	}
}

async function stopProcess(
	child: ChildProcessWithoutNullStreams,
): Promise<void> {
	if (child.exitCode !== null || child.signalCode !== null) return;
	child.kill("SIGTERM");
	const exited = once(child, "exit");
	const timeout = new Promise<"timeout">((resolve) => {
		setTimeout(() => resolve("timeout"), 5_000).unref();
	});
	if ((await Promise.race([exited, timeout])) === "timeout") {
		child.kill("SIGKILL");
		await once(child, "exit");
	}
}

async function waitForNext(
	origin: string,
	child: ChildProcessWithoutNullStreams,
	logs: () => string,
): Promise<void> {
	const deadline = Date.now() + 30_000;
	while (Date.now() < deadline) {
		if (child.exitCode !== null) {
			throw new Error(
				`next start exited early with ${child.exitCode}\n${logs()}`,
			);
		}
		try {
			const response = await fetch(`${origin}/login`, {
				signal: AbortSignal.timeout(2_000),
			});
			if (response.status < 500) return;
		} catch {}
		await new Promise((resolve) => setTimeout(resolve, 200));
	}
	throw new Error(`next start did not become ready\n${logs()}`);
}

test("production Next serves all four seller preview routes and the read-only guard holds after hydration", {
	skip: !RUN_SMOKE,
	timeout: 90_000,
}, async (context) => {
	await access(".next/BUILD_ID");

	if (
		CONFIGURED_API_BASE &&
		!isLoopbackHost(new URL(CONFIGURED_API_BASE).hostname)
	) {
		throw new Error(
			`SELLER_PREVIEW_SSR_API_BASE_URL must be a loopback address (got ${CONFIGURED_API_BASE}): ` +
				"tests never reach a real host",
		);
	}
	const sellerId = CONFIGURED_SELLER_ID ?? `98${Date.now()}`;
	const seenRequests: string[] = [];
	const apiServer = CONFIGURED_API_BASE ? null : startApiStub(sellerId);
	const apiPort = apiServer ? await listen(apiServer) : null;
	const apiBase = CONFIGURED_API_BASE ?? `http://127.0.0.1:${apiPort}/api/v1`;
	const appPort = await reservePort();
	const origin = `http://127.0.0.1:${appPort}`;

	const nextBin = fileURLToPath(
		new URL("../node_modules/next/dist/bin/next", import.meta.url),
	);
	const child = spawn(
		process.execPath,
		[nextBin, "start", "-H", "127.0.0.1", "-p", String(appPort)],
		{
			cwd: process.cwd(),
			env: hermeticEnv({
				API_BASE_URL: apiBase,
				NEXT_TELEMETRY_DISABLED: "1",
				PORT: String(appPort),
			}),
			stdio: ["ignore", "pipe", "pipe"],
		},
	);
	let childOutput = "";
	const appendOutput = (chunk: Buffer) => {
		childOutput = `${childOutput}${chunk.toString()}`.slice(-20_000);
	};
	child.stdout.on("data", appendOutput);
	child.stderr.on("data", appendOutput);

	context.after(async () => {
		await stopProcess(child);
		if (apiServer) await close(apiServer);
	});

	await waitForNext(origin, child, () => childOutput);

	for (const { suffix } of ROUTES) {
		const pathname = `/seller-center/preview${suffix}`;
		const response = await fetch(`${origin}${pathname}`, {
			headers: {
				accept: "text/html",
				cookie: "hk_session=opaque",
			},
			redirect: "manual",
			signal: AbortSignal.timeout(20_000),
		});
		const html = await response.text();

		assert.equal(response.status, 200, `${pathname}\n${childOutput}`);
		assert.match(
			response.headers.get("content-type") ?? "",
			/^text\/html\b/,
			pathname,
		);
		assert.doesNotMatch(html, ERROR_SHELL, pathname);
	}

	const rawChannel = process.env.PW_CHANNEL ?? "chrome";
	const channel = rawChannel === "bundled" ? undefined : rawChannel;
	const browser = await chromium.launch({ headless: true, channel });
	context.after(() => browser.close());
	for (const { suffix, marker } of ROUTES) {
		const pathname = `/seller-center/preview${suffix}`;
		const page = await browser.newPage();
		const runtimeIssues: string[] = [];
		page.on("pageerror", (error) => {
			runtimeIssues.push(`pageerror: ${error.message}`);
		});
		page.on("console", (message) => {
			if (message.type() === "error") {
				runtimeIssues.push(`console.error: ${message.text()}`);
			}
		});
		await installBrowserApiStub(page, origin, sellerId, seenRequests);
		await page
			.context()
			.addCookies([{ name: "hk_session", value: "opaque", url: origin }]);
		await page.addInitScript(() => {
			localStorage.setItem("hkui:auth:active-role", "seller");
			sessionStorage.setItem("hawkr:initial-loader-seen", "1");
		});

		const response = await page.goto(`${origin}${pathname}`, {
			waitUntil: "domcontentloaded",
			timeout: 20_000,
		});
		assert.equal(response?.status(), 200, `${pathname}\n${childOutput}`);
		const previewContent = page.locator(
			'[data-storefront-preview-readonly="true"]',
		);
		await waitAttachedOrExplain(
			page,
			'[data-storefront-preview-readonly="true"]',
			runtimeIssues,
			pathname,
		);
		await waitAttachedOrExplain(
			page,
			'[data-auth-status]:not([data-auth-status="unknown"])',
			runtimeIssues,
			pathname,
		);
		const pageText = await page.locator("main.page-content").innerText();
		const previewText = (await previewContent.innerText()).trim();
		assert(previewText.length > 0, `${pathname} rendered an empty preview tab`);
		if (!CONFIGURED_API_BASE) {
			assert(
				pageText.includes(marker),
				`${pathname} is missing its route content marker: ${marker}`,
			);
		}
		assert.doesNotMatch(pageText, ERROR_SHELL, pathname);

		const probe = await probeReadonlyBoundary(page);
		assert.equal(
			probe.insidePrevented,
			true,
			`${pathname} did not cancel a click inside the read-only boundary — the preview is interactive`,
		);
		assert.equal(
			probe.outsidePrevented,
			false,
			`${pathname} cancelled a click outside the boundary too, so the probe proves nothing about the guard`,
		);

		for (const tabSuffix of ["", "/posts", "/messages", "/reviews"]) {
			const href = `/seller-center/preview${tabSuffix}`;
			const tab = page.locator(`a[role="tab"][href="${href}"]`);
			await tab.waitFor({ state: "visible", timeout: 10_000 });
			assert.equal(
				await tab.getAttribute("aria-selected"),
				tabSuffix === suffix ? "true" : "false",
				`${pathname} has the wrong active tab for ${href}`,
			);
		}

		await page.waitForTimeout(300);
		assert.deepEqual(runtimeIssues, [], pathname);
		await page.close();
	}

	const seen = new Set(seenRequests);
	const root = `/api/v1/public/sellers/${sellerId}`;
	for (const expected of [
		"SellerCatalogAppService/ListMyProducts",
		"SocialAppService/ListMyPosts",
		"ReviewPublicService/ListStoreReviews",
		"ReviewPublicService/GetStoreReviewStats",
		`${root}/forum`,
	]) {
		assert(
			seen.has(expected),
			`the preview never requested ${expected}\nSeen:\n${seenRequests.join("\n")}`,
		);
	}
	for (const forbidden of [`${root}`, `${root}/products`, `${root}/posts`]) {
		assert(
			!seen.has(forbidden),
			`the preview read the public ${forbidden} instead of the owner's own source`,
		);
	}
});
