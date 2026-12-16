import assert from "node:assert/strict";
import { type ChildProcess, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { hermeticEnv } from "./helpers/hermetic-env";

const websiteRoot = fileURLToPath(new URL("..", import.meta.url));
const nextExecutable = join(websiteRoot, "node_modules/.bin/next");

async function reservePort(): Promise<number> {
	const server = createServer();
	server.listen(0, "127.0.0.1");
	await once(server, "listening");
	const address = server.address();
	assert.ok(address && typeof address !== "string");
	const port = address.port;
	server.close();
	await once(server, "close");
	return port;
}

async function waitForPage(
	url: string,
	process: ChildProcess,
	getOutput: () => string,
): Promise<Response> {
	const deadline = Date.now() + 60_000;
	while (Date.now() < deadline) {
		if (process.exitCode !== null) {
			throw new Error(`Next exited before ready: ${getOutput()}`);
		}
		try {
			const response = await fetch(url);
			if (response.status === 200) return response;
		} catch {}
		await new Promise((resolve) => setTimeout(resolve, 200));
	}
	throw new Error(`Next did not become ready: ${getOutput()}`);
}

async function buildFixture(
	fixture: string,
	env: NodeJS.ProcessEnv,
): Promise<string> {
	const build = spawn(nextExecutable, ["build", "--webpack"], {
		cwd: fixture,
		env: hermeticEnv({}, env),
		stdio: ["ignore", "pipe", "pipe"],
	});
	let output = "";
	const appendOutput = (chunk: Buffer) => {
		output = `${output}${chunk.toString()}`.slice(-8_000);
	};
	build.stdout?.on("data", appendOutput);
	build.stderr?.on("data", appendOutput);
	const [code] = (await once(build, "exit")) as [number | null];
	assert.equal(code, 0, `Next build failed: ${output}`);
	return output;
}

test("a rejected use cache read is retried on the next request", {
	timeout: 180_000,
}, async (t) => {
	let upstreamReads = 0;
	const upstream = createServer((_request, response) => {
		upstreamReads += 1;
		response.end(upstreamReads === 1 ? "partial" : "complete");
	});
	upstream.listen(0, "127.0.0.1");
	await once(upstream, "listening");
	const upstreamAddress = upstream.address();
	assert.ok(upstreamAddress && typeof upstreamAddress !== "string");
	let fixture: string | undefined;
	let next: ChildProcess | undefined;
	t.after(async () => {
		if (next && next.exitCode === null) {
			next.kill("SIGTERM");
			await Promise.race([
				once(next, "exit"),
				new Promise((resolve) => setTimeout(resolve, 5_000)),
			]);
		}
		await new Promise<void>((resolve) => upstream.close(() => resolve()));
		if (fixture) await rm(fixture, { recursive: true, force: true });
	});

	fixture = await mkdtemp(join(tmpdir(), "hawkr-home-cache-throw-"));
	const app = join(fixture, "app");
	const lib = join(fixture, "lib");
	await mkdir(app);
	await mkdir(lib);
	await symlink(
		join(websiteRoot, "node_modules"),
		join(fixture, "node_modules"),
	);
	await writeFile(
		join(fixture, "package.json"),
		JSON.stringify({
			private: true,
			type: "module",
			dependencies: { next: "16.4.5", react: "19.3.1", "react-dom": "19.3.1" },
		}),
	);
	await writeFile(
		join(fixture, "next.config.mjs"),
		"export default { cacheComponents: true };",
	);
	await writeFile(
		join(app, "layout.tsx"),
		"export default function Layout({ children }: { children: React.ReactNode }) { return <html><body>{children}</body></html>; }",
	);
	await writeFile(
		join(app, "global-error.tsx"),
		'"use client"; export default function GlobalError() { return <html><body><main>failed</main></body></html>; }',
	);
	await writeFile(
		join(lib, "read.ts"),
		[
			"export async function readHomeBlocks() {",
			'\t"use cache";',
			`\tconst response = await fetch("http://127.0.0.1:${upstreamAddress.port}/blocks");`,
			"\tconst value = await response.text();",
			'\tif (value === "partial") throw new Error();',
			"\treturn value;",
			"}",
		].join("\n"),
	);
	await writeFile(
		join(app, "page.tsx"),
		[
			'import { Suspense } from "react";',
			'import { connection } from "next/server";',
			'import { readHomeBlocks } from "../lib/read";',
			"async function Home() {",
			"\tawait connection();",
			"\ttry { return <main>{await readHomeBlocks()}</main>; }",
			"\tcatch { return <main>caught</main>; }",
			"}",
			"export default function Page() { return <Suspense fallback={<main>loading</main>}><Home /></Suspense>; }",
		].join("\n"),
	);

	const env = {
		...process.env,
		NEXT_TELEMETRY_DISABLED: "1",
	};
	await buildFixture(fixture, env);
	const port = await reservePort();
	let output = "";
	next = spawn(nextExecutable, ["start", "-p", String(port)], {
		cwd: fixture,
		env: hermeticEnv({}, env),
		stdio: ["ignore", "pipe", "pipe"],
	});
	const appendOutput = (chunk: Buffer) => {
		output = `${output}${chunk.toString()}`.slice(-8_000);
	};
	next.stdout?.on("data", appendOutput);
	next.stderr?.on("data", appendOutput);
	const baseUrl = `http://127.0.0.1:${port}`;
	const first = await waitForPage(baseUrl, next, () => output);
	assert.match(await first.text(), /<main>caught<\/main>/);
	const second = await fetch(baseUrl);
	assert.equal(second.status, 200);
	assert.match(await second.text(), /<main>complete<\/main>/);
	assert.equal(upstreamReads, 2);
});
