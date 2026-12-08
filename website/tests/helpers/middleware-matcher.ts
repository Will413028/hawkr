import { tryToParsePath } from "next/dist/lib/try-to-parse-path";
import { config } from "../../middleware";

export function compiledMatcher(): RegExp {
	const [source] = config.matcher;
	const compiled = tryToParsePath(source);
	if (!compiled.regexStr) {
		throw new Error(`config.matcher does not compile: ${source}`);
	}
	return new RegExp(compiled.regexStr);
}
