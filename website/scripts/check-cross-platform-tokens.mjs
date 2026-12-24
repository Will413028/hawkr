import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import postcss from "postcss";

const defaultRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const contractPath = "design-system/cross-platform-tokens.json";

const themeSelectors = {
	light: [":root"],
	dark: ['[data-theme="dark"]', "[data-theme='dark']"],
};

export const appearances = {
	light: "light",
	dark: "dark",
	lightHighContrast: "light",
	darkHighContrast: "dark",
};

function cssThemeTokens(source, path) {
	const themes = { light: new Map(), dark: new Map() };
	postcss.parse(source, { from: path }).walkRules((rule) => {
		if (rule.parent?.type !== "root") return;
		const selectors = rule.selector.split(",").map((part) => part.trim());
		for (const [theme, accepted] of Object.entries(themeSelectors)) {
			if (!selectors.some((selector) => accepted.includes(selector))) continue;
			for (const node of rule.nodes) {
				if (node.type === "decl" && node.prop.startsWith("--"))
					themes[theme].set(node.prop, node.value);
			}
		}
	});
	return themes;
}

function resolveCss(value, pool, seen = new Set()) {
	return value.replace(/var\(\s*(--[\w-]+)\s*\)/g, (_, key) => {
		if (seen.has(key)) throw new Error(`Circular CSS alias ${key}`);
		if (!pool.has(key)) throw new Error(`Missing CSS alias ${key}`);
		return resolveCss(pool.get(key), pool, new Set([...seen, key]));
	});
}

function number(value) {
	const cleaned = value.trim();
	if (/^-?\d+(?:\.\d+)?$/.test(cleaned)) return Number(cleaned);
	const fraction = /^(-?\d+(?:\.\d+)?)\s*\/\s*(\d+(?:\.\d+)?)$/.exec(cleaned);
	if (fraction && Number(fraction[2]) !== 0)
		return Number(fraction[1]) / Number(fraction[2]);
	throw new Error(`Unsupported numeric token ${value}`);
}

function splitTopLevel(input) {
	const parts = [];
	let depth = 0;
	let start = 0;
	for (let index = 0; index < input.length; index++) {
		if (input[index] === "(") depth++;
		else if (input[index] === ")") depth--;
		else if (input[index] === "," && depth === 0) {
			parts.push(input.slice(start, index));
			start = index + 1;
		}
	}
	parts.push(input.slice(start));
	return parts.map((part) => part.trim());
}

function parseHex(input) {
	const match = /^#([\da-f]{3}|[\da-f]{6})$/i.exec(input);
	if (!match) return undefined;
	const digits =
		match[1].length === 3
			? [...match[1]].map((char) => char.repeat(2)).join("")
			: match[1];
	return {
		channels: [0, 2, 4].map((at) =>
			Number.parseInt(digits.slice(at, at + 2), 16),
		),
		alpha: 1,
	};
}

function parseRgb(input) {
	const match = /^rgb\(\s*(\d+)\s+(\d+)\s+(\d+)\s*\/\s*(\d*\.?\d+)\s*\)$/i.exec(
		input,
	);
	if (!match) return undefined;
	const channels = match.slice(1, 4).map(Number);
	const alpha = Number(match[4]);
	if (channels.some((channel) => channel > 255) || alpha > 1) return undefined;
	return { channels, alpha };
}

function parseColorMix(input) {
	const match = /^color-mix\(([\s\S]*)\)$/i.exec(input);
	if (!match) return undefined;
	const [space, first, second, ...rest] = splitTopLevel(match[1]);
	const weighted = /^([\s\S]+?)\s+(\d*\.?\d+)%$/.exec(first ?? "");
	if (space !== "in srgb" || !weighted || !second || rest.length)
		return undefined;
	const share = Number(weighted[2]) / 100;
	if (share > 1) return undefined;
	const a = parseColor(weighted[1]);
	const b = parseColor(second);
	const alpha = share * a.alpha + (1 - share) * b.alpha;
	return {
		channels: a.channels.map((channel, index) =>
			alpha === 0
				? 0
				: (share * a.alpha * channel +
						(1 - share) * b.alpha * b.channels[index]) /
					alpha,
		),
		alpha,
	};
}

function parseColor(value) {
	const input = value.trim();
	const color = parseHex(input) ?? parseRgb(input) ?? parseColorMix(input);
	if (!color) throw new Error(`Unsupported color ${input}`);
	return color;
}

function hexColor(value) {
	const { channels, alpha } = parseColor(value);
	const bytes = [...channels, alpha * 255].map((part) => Math.round(part));
	if (bytes[3] === 255) bytes.pop();
	return `#${bytes.map((byte) => byte.toString(16).padStart(2, "0")).join("")}`;
}

function normalize(value, type) {
	const input = value.trim();
	if (type === "color") {
		const color = hexColor(input);
		if (color.length !== 7)
			throw new Error(`Unsupported opaque color ${input}`);
		return color;
	}
	if (type === "dimension") {
		const css = /^([\d.]+)(px|rem)$/.exec(input);
		return css ? Number(css[1]) * (css[2] === "rem" ? 16 : 1) : number(input);
	}
	if (type === "number") return number(input);
	if (type === "duration") {
		const match = /^(\d+)ms$/.exec(input);
		if (!match) throw new Error(`Unsupported duration ${input}`);
		return Number(match[1]);
	}
	if (type === "cubicBezier") {
		const match = /^cubic-bezier\(([^)]+)\)$/.exec(input);
		if (!match) throw new Error(`Unsupported easing ${input}`);
		const points = match[1].split(",").map(number);
		if (points.length !== 4)
			throw new Error(`Expected four easing points: ${input}`);
		return points;
	}
	if (type === "string") return input.replace(/^['"]|['"]$/g, "");
	throw new Error(`Unsupported token type ${type}`);
}

export function checkCrossPlatformTokens({
	webRoot = defaultRoot,
	contract,
} = {}) {
	const manifest =
		contract ??
		JSON.parse(readFileSync(resolve(webRoot, contractPath), "utf8"));
	if (manifest.schemaVersion !== 1)
		throw new Error("Unsupported cross-platform token schema");
	const failures = [];
	const sourceCache = new Map();
	const cssPool = new Map();
	const darkPool = new Map();
	for (const [id, source] of Object.entries(manifest.sources)) {
		try {
			if (source.platform !== "web" || source.format !== "css")
				throw new Error(
					`Unsupported source ${source.platform}/${source.format}`,
				);
			const path = resolve(webRoot, source.path);
			const themes = cssThemeTokens(readFileSync(path, "utf8"), path);
			sourceCache.set(id, themes);
			for (const [key, value] of themes.light) cssPool.set(key, value);
			for (const [key, value] of themes.dark) darkPool.set(key, value);
		} catch (error) {
			failures.push(`${id}: ${error.message}`);
		}
	}
	const pools = {
		light: cssPool,
		dark: new Map([...cssPool, ...darkPool]),
	};
	let checked = 0;
	let exceptionChecks = 0;
	const ids = new Set();
	for (const [kind, entries] of [
		["canonical", manifest.tokens],
		["exception", manifest.exceptions],
	]) {
		for (const entry of entries) {
			if (ids.has(entry.id)) failures.push(`Duplicate contract ID ${entry.id}`);
			ids.add(entry.id);
			if (!entry.bindings?.length)
				failures.push(`${entry.id}: no source bindings`);
			for (const binding of entry.bindings ?? []) {
				const source = manifest.sources[binding.source];
				const label = `${entry.id} [${binding.source}:${binding.key}${binding.property ? `.${binding.property}` : ""}]`;
				if (!source) {
					failures.push(`${label}: unknown source`);
					continue;
				}
				checked++;
				if (kind === "exception") exceptionChecks++;
				try {
					if (!sourceCache.has(binding.source))
						throw new Error("Source unavailable");
					const content = sourceCache.get(binding.source).light;
					if (!content.has(binding.key))
						throw new Error("Missing root CSS token");
					const raw = resolveCss(content.get(binding.key), cssPool);
					const actual = normalize(raw, entry.type);
					const expected = kind === "exception" ? binding.value : entry.value;
					if (JSON.stringify(actual) !== JSON.stringify(expected)) {
						throw new Error(
							`expected ${JSON.stringify(expected)}, found ${JSON.stringify(actual)}${kind === "exception" ? " (review and update the tracked exception)" : ""}`,
						);
					}
				} catch (error) {
					failures.push(`${label}: ${error.message}`);
				}
			}
		}
	}
	let appChecks = 0;
	for (const role of manifest.app?.colors ?? []) {
		if (ids.has(role.id)) failures.push(`Duplicate contract ID ${role.id}`);
		ids.add(role.id);
		for (const [appearance, theme] of Object.entries(appearances)) {
			const binding = role[appearance];
			const label = `${role.id}.${appearance} [${binding?.source}:${binding?.key}]`;
			checked++;
			appChecks++;
			try {
				if (!binding) throw new Error("Missing appearance");
				if (!sourceCache.has(binding.source))
					throw new Error("Source unavailable");
				const themes = sourceCache.get(binding.source);
				const content =
					theme === "dark"
						? new Map([...themes.light, ...themes.dark])
						: themes.light;
				if (!content.has(binding.key))
					throw new Error(`Missing ${theme} CSS token`);
				const actual = hexColor(
					resolveCss(pools[theme].get(binding.key), pools[theme]),
				);
				if (actual !== binding.value)
					throw new Error(
						`expected ${JSON.stringify(binding.value)}, found ${JSON.stringify(actual)}`,
					);
			} catch (error) {
				failures.push(`${label}: ${error.message}`);
			}
		}
	}
	for (const group of ["spacing", "radius"]) {
		for (const id of manifest.app?.[group] ?? []) {
			const entry = [...manifest.tokens, ...manifest.exceptions].find(
				(candidate) => candidate.id === id,
			);
			if (entry?.type !== "dimension")
				failures.push(`app.${group}: ${id} is not a dimension token`);
		}
	}
	if (!manifest.tokens.length || !checked)
		failures.push("Contract has no active canonical checks");
	return {
		passed: failures.length === 0,
		checked,
		exceptionChecks,
		appChecks,
		canonicalTokens: manifest.tokens.length,
		failures,
	};
}

function main() {
	const args = process.argv.slice(2);
	if (args.includes("--help")) {
		console.log("Usage: node scripts/check-cross-platform-tokens.mjs");
		return;
	}
	if (args.length) throw new Error(`Unknown argument: ${args[0]}`);
	const result = checkCrossPlatformTokens();
	if (!result.passed) {
		console.error(
			`Cross-platform token gate failed:\n${result.failures.join("\n")}`,
		);
		process.exitCode = 1;
		return;
	}
	console.log(
		`Cross-platform token gate passed: ${result.canonicalTokens} canonical tokens, ${result.checked} source checks (${result.exceptionChecks} tracked-exception checks, ${result.appChecks} app appearance checks).`,
	);
	console.log(
		"Scope: source declarations, light theme (app color roles also the dark theme), nominal 16px Web root; not rendered parity or complete token adoption.",
	);
}

if (
	process.argv[1] &&
	resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
	try {
		main();
	} catch (error) {
		console.error(error.message);
		process.exitCode = 1;
	}
}
