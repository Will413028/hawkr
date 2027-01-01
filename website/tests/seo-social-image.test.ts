import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { readdir, readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";
import { __setEnvForTest } from "../lib/config/env";
import { __setFlavorForTest } from "../lib/config/flavor";
import { messagesFor } from "../lib/intl/config";
import {
	buildPageMetadata,
	buildRootMetadata,
	SOCIAL_IMAGE_PATH,
	socialImages,
} from "../lib/seo/metadata";

process.env.NEXT_PUBLIC_API_BASE_URL = "https://example.com";

process.env.NEXT_PUBLIC_WEB_ORIGIN = "https://example.com";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const SCAN_DIRS = ["app", "features"];
const SOURCE_FILE = /\.[jt]sx?$/;

const TEST_FILE = /\.(test|spec|unit\.test)\.[jt]sx?$/;

interface FoundOpenGraph {
	file: string;
	line: number;

	images: string;
}

async function* walkFiles(dir: string): AsyncGenerator<string> {
	for (const entry of await readdir(dir, { withFileTypes: true })) {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) {
			if (entry.name === "__tests__") continue;
			yield* walkFiles(full);
		} else if (SOURCE_FILE.test(entry.name) && !TEST_FILE.test(entry.name)) {
			yield full;
		}
	}
}

function propertyKey(name: ts.PropertyName): string | null {
	if (ts.isIdentifier(name) || ts.isStringLiteral(name)) return name.text;
	return null;
}

function describeImages(og: ts.ObjectLiteralExpression): string {
	for (const prop of og.properties) {
		if (ts.isPropertyAssignment(prop) && propertyKey(prop.name) === "images") {
			const init = prop.initializer;
			if (
				ts.isCallExpression(init) &&
				ts.isIdentifier(init.expression) &&
				init.expression.text === "socialImages"
			) {
				return "socialImages()";
			}
			return init.getText().replace(/\s+/g, " ").slice(0, 60);
		}
		if (ts.isSpreadAssignment(prop)) return `...${prop.expression.getText()}`;
	}
	return "<missing>";
}

async function collectOpenGraphBlocks(): Promise<FoundOpenGraph[]> {
	const found: FoundOpenGraph[] = [];
	for (const dir of SCAN_DIRS) {
		for await (const file of walkFiles(path.join(ROOT, dir))) {
			const source = await readFile(file, "utf8");
			const sf = ts.createSourceFile(
				file,
				source,
				ts.ScriptTarget.Latest,
				true,
				ts.ScriptKind.TSX,
			);
			const visit = (node: ts.Node) => {
				if (
					ts.isPropertyAssignment(node) &&
					propertyKey(node.name) === "openGraph" &&
					ts.isObjectLiteralExpression(node.initializer)
				) {
					found.push({
						file: path.relative(ROOT, file),
						line: sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1,
						images: describeImages(node.initializer),
					});
				}
				ts.forEachChild(node, visit);
			};
			ts.forEachChild(sf, visit);
		}
	}
	return found.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);
}

const blocks = await collectOpenGraphBlocks();

test("every page-declared openGraph names its images via socialImages()", () => {
	const offenders = blocks.filter((b) => b.images !== "socialImages()");
	assert.deepEqual(
		offenders.map((b) => `${b.file}:${b.line} → images: ${b.images}`),
		[],
		`An openGraph block that does not route its images through socialImages() ` +
			`ships a page with no share picture the moment its own image is absent ` +
			`— and declaring the block is what threw away the site card. Write ` +
			`images: socialImages(maybeUrl); the helper falls back for you.`,
	);
});

test("the scan reaches the openGraph blocks it is meant to guard", () => {
	assert.ok(
		blocks.length >= 6,
		`expected the openGraph scan to reach the hand-written blocks under ` +
			`${SCAN_DIRS.join("/, ")}/, found ${blocks.length}`,
	);
});

test("socialImages falls back to the site card, never to an empty list", () => {
	assert.deepEqual(socialImages(), [{ url: SOCIAL_IMAGE_PATH }]);
	assert.deepEqual(socialImages(null), [{ url: SOCIAL_IMAGE_PATH }]);
	assert.deepEqual(socialImages(undefined), [{ url: SOCIAL_IMAGE_PATH }]);
	assert.deepEqual(socialImages(""), [{ url: SOCIAL_IMAGE_PATH }]);
	assert.deepEqual(socialImages("   "), [{ url: SOCIAL_IMAGE_PATH }]);
	assert.deepEqual(socialImages("https://img.example/a.jpg"), [
		{ url: "https://img.example/a.jpg" },
	]);
});

test("buildPageMetadata gives a page a share image without being asked", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const og = buildPageMetadata({
		title: "常見問題",
		description: "d",
		path: "/faq",
		locale: "zh-TW",
	}).openGraph as { images: unknown };
	assert.deepEqual(og.images, [{ url: SOCIAL_IMAGE_PATH }]);
	__setEnvForTest(null);
	__setFlavorForTest(null);
});

function opengraphImageRoute(): {
	alt: string;
	width: number;
	height: number;
	contentType: string;
} {
	const file = path.join(ROOT, "app/opengraph-image.tsx");
	const sf = ts.createSourceFile(
		file,
		readFileSync(file, "utf8"),
		ts.ScriptTarget.Latest,
		true,
		ts.ScriptKind.TSX,
	);
	const exportsByName = new Map<string, ts.Expression>();
	for (const statement of sf.statements) {
		if (!ts.isVariableStatement(statement)) continue;
		for (const decl of statement.declarationList.declarations) {
			if (ts.isIdentifier(decl.name) && decl.initializer) {
				exportsByName.set(decl.name.text, decl.initializer);
			}
		}
	}
	const literal = (name: string) => {
		const init = exportsByName.get(name);
		assert.ok(init, `app/opengraph-image.tsx no longer exports ${name}`);
		return init;
	};
	const size = literal("size");
	assert.ok(ts.isObjectLiteralExpression(size));
	const dimension = (key: string) => {
		const prop = size.properties.find(
			(p): p is ts.PropertyAssignment =>
				ts.isPropertyAssignment(p) && propertyKey(p.name) === key,
		);
		assert.ok(prop && ts.isNumericLiteral(prop.initializer), `size.${key}`);
		return Number(prop.initializer.text);
	};
	const text = (name: string) => {
		const init = literal(name);
		assert.ok(ts.isStringLiteralLike(init), name);
		return init.text;
	};
	assert.equal(
		literal("alt").getText(sf),
		"messagesFor(defaultLocale).content.brand.title",
	);
	return {
		alt: messagesFor("zh-TW").content.brand.title,
		width: dimension("width"),
		height: dimension("height"),
		contentType: text("contentType"),
	};
}

test("the root names the site card itself: the file convention sits one segment above its layouts", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const route = opengraphImageRoute();
	const og = buildRootMetadata("zh-TW").openGraph as { images?: unknown };
	assert.deepEqual(og.images, [
		{
			url: SOCIAL_IMAGE_PATH,
			width: route.width,
			height: route.height,
			type: route.contentType,
			alt: route.alt,
		},
	]);
	__setEnvForTest(null);
	__setFlavorForTest(null);
});

test("the root's picture is described in the page's language", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const alt = (locale: "zh-TW" | "en") =>
		(
			buildRootMetadata(locale).openGraph as {
				images: Array<{ alt: string }>;
			}
		).images[0].alt;
	assert.equal(alt("zh-TW"), opengraphImageRoute().alt);
	assert.equal(
		alt("en"),
		"Hawkr — The online marketplace for independent shops",
	);
	__setEnvForTest(null);
	__setFlavorForTest(null);
});

test("the root names no twitter images: a card follows the og:image of its own page", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const twitter = buildRootMetadata("zh-TW").twitter as Record<string, unknown>;
	assert.ok(
		!("images" in twitter),
		"root twitter must not declare images — they follow openGraph.images",
	);
	__setEnvForTest(null);
	__setFlavorForTest(null);
});

test("the one root in the file's own segment leaves the picture to the file convention", () => {
	__setFlavorForTest("prod");
	__setEnvForTest(null);
	const og = buildRootMetadata("zh-TW", { shareImage: false })
		.openGraph as Record<string, unknown>;
	assert.ok(!("images" in og));
	const source = readFileSync(
		path.join(ROOT, "app/global-not-found.tsx"),
		"utf8",
	);
	assert.match(
		source,
		/buildRootMetadata\(defaultLocale, \{ shareImage: false \}\)/,
	);
	__setEnvForTest(null);
	__setFlavorForTest(null);
});
