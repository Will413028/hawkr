import { readdirSync, readFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("../../../", import.meta.url));
const APP_ROOT = join(ROOT, "app");

function walk(directory: string): string[] {
	const files: string[] = [];
	for (const entry of readdirSync(directory, { withFileTypes: true })) {
		const path = join(directory, entry.name);
		if (entry.isDirectory()) files.push(...walk(path));
		else files.push(path);
	}
	return files;
}

function routeSegment(segment: string): string | null {
	if (segment === "[locale]") return null;
	if (segment.startsWith("@")) return null;
	if (/^\([^)]+\)$/.test(segment)) return null;
	const intercepted = segment.match(/^\(\.{1,3}\)(.+)$/);
	return intercepted?.[1] ?? segment;
}

function routeForPage(file: string): string | null {
	const rawSegments = relative(APP_ROOT, file).split(sep).slice(0, -1);
	if (rawSegments.some((segment) => segment.startsWith("@"))) return null;
	const segments = rawSegments
		.map(routeSegment)
		.filter((segment): segment is string => Boolean(segment));
	return `/${segments.join("/")}`.replace(/\/+$/, "") || "/";
}

export function discoverAppPageRoutes(options?: {
	includeDynamic?: boolean;
}): string[] {
	const includeDynamic = options?.includeDynamic ?? true;
	const routes = walk(APP_ROOT)
		.filter((file) => /(?:^|\/)page\.(?:ts|tsx)$/.test(file))
		.map(routeForPage)
		.filter((route): route is string => Boolean(route))
		.filter((route) => includeDynamic || !route.includes("["));
	return [...new Set(routes)].sort();
}

export interface PermanentRedirect {
	source: string;
	destination: string;
}

export function discoverPermanentRedirects(): PermanentRedirect[] {
	const config = readFileSync(join(ROOT, "next.config.ts"), "utf8");
	return [
		...config.matchAll(
			/\{\s*source:\s*"([^"]+)",\s*destination:\s*"([^"]+)",\s*permanent:\s*true\s*,?\s*\}/g,
		),
	].map((match) => ({
		source: match[1],
		destination: match[2],
	}));
}

export function isRedirectOnlyPageSource(src: string): boolean {
	if (!/\bredirect\s*\(/.test(src)) return false;
	const body = src.match(
		/export\s+default\s+(?:async\s+)?function\s+\w*\s*\([^)]*\)\s*\{([\s\S]*?)\n\}/,
	)?.[1];
	if (!body) return false;
	const meaningful = body
		.split("\n")
		.map((line) => line.trim())
		.filter((line) => line && !line.startsWith("//") && !line.startsWith("*"));
	if (meaningful.length === 0) return false;
	const start = meaningful.findIndex((line) => /^redirect\s*\(/.test(line));
	if (start === -1) return false;
	let depth = 0;
	let end = -1;
	for (let i = start; i < meaningful.length && end === -1; i++) {
		for (const ch of meaningful[i]) {
			if (ch === "(") depth++;
			else if (ch === ")") depth--;
		}
		if (depth === 0) end = i;
	}
	if (end !== meaningful.length - 1) return false;
	const GUARD_ONLY =
		/^if\s*\(.*\)\s*(?:return\s+)?(?:notFound|forbidden|unauthorized|redirect)\s*\(/;
	return meaningful.slice(0, start).every((line) => GUARD_ONLY.test(line));
}

export function discoverRedirectOnlyPages(): string[] {
	const routes = walk(APP_ROOT)
		.filter((file) => /(?:^|\/)page\.(?:ts|tsx)$/.test(file))
		.filter((file) => isRedirectOnlyPageSource(readFileSync(file, "utf8")))
		.map(routeForPage)
		.filter((route): route is string => Boolean(route));
	return [...new Set(routes)].sort();
}
