import { fileURLToPath, pathToFileURL } from "node:url";

const GUARD = pathToFileURL(
	fileURLToPath(new URL("../setup/hermetic.mjs", import.meta.url)),
).href;

type Env = Record<string, string | undefined>;

export function hermeticEnv(extra: Env = {}, base: Env = process.env): Env {
	const nodeOptions = [base.NODE_OPTIONS, `--import ${GUARD}`]
		.filter(Boolean)
		.join(" ");
	return { ...base, ...extra, NODE_OPTIONS: nodeOptions };
}
