import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import postcss from "postcss";

const defaultRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const contractPath = "design-system/cross-platform-tokens.json";

function cssRootTokens(source, path) {
	const values = new Map();
	postcss.parse(source, { from: path }).walkRules((rule) => {
		if (
			rule.parent?.type !== "root" ||
			!rule.selector
				.split(",")
				.map((part) => part.trim())
				.includes(":root")
		)
			return;
		for (const node of rule.nodes) {
			if (node.type === "decl" && node.prop.startsWith("--"))
				values.set(node.prop, node.value);
		}
	});
	return values;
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

function normalize(value, type) {
	const input = value.trim();
	if (type === "color") {
		if (/^#[\da-f]{6}$/i.test(input)) return input.toLowerCase();
		if (/^#[\da-f]{3}$/i.test(input))
			return `#${[...input.slice(1)]
				.map((char) => char.repeat(2))
				.join("")
				.toLowerCase()}`;
		throw new Error(`Unsupported opaque color ${input}`);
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

/** Validate declarations against the source contract; never modifies source. */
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
	for (const [id, source] of Object.entries(manifest.sources)) {
		try {
			if (source.platform !== "web" || source.format !== "css")
				throw new Error(
					`Unsupported source ${source.platform}/${source.format}`,
				);
			const path = resolve(webRoot, source.path);
			const values = cssRootTokens(readFileSync(path, "utf8"), path);
			sourceCache.set(id, values);
			for (const [key, value] of values) cssPool.set(key, value);
		} catch (error) {
			failures.push(`${id}: ${error.message}`);
		}
	}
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
					const content = sourceCache.get(binding.source);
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
	if (!manifest.tokens.length || !checked)
		failures.push("Contract has no active canonical checks");
	return {
		passed: failures.length === 0,
		checked,
		exceptionChecks,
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
		`Cross-platform token gate passed: ${result.canonicalTokens} canonical tokens, ${result.checked} source checks (${result.exceptionChecks} tracked-exception checks).`,
	);
	console.log(
		"Scope: source declarations, light theme, nominal 16px Web root; not rendered parity or complete token adoption.",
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
