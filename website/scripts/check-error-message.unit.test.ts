import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";
import { describe, expect, it } from "vitest";
import {
	collectHanErrors,
	collectViolations,
	projectProgram,
	scanHanErrors,
} from "./check-error-message";

function scan(source: string): string[] {
	const root = mkdtempSync(join(tmpdir(), "error-message-gate-"));
	try {
		mkdirSync(join(root, "features"));
		const file = join(root, "features", "sample.ts");
		writeFileSync(file, `${source}\nexport {};\n`);
		const program = ts.createProgram([file], {
			strict: true,
			noEmit: true,
			target: ts.ScriptTarget.ES2022,
			types: [],
		});
		return collectViolations(program, root).map((v) => v.text);
	} finally {
		rmSync(root, { recursive: true, force: true });
	}
}

describe("error message gate", { timeout: 300_000 }, () => {
	it("rejects an error's message or string form reaching a value", () => {
		expect(
			scan(`declare const error: Error | null;
export const a = error?.message;
export const b = String(error);
declare const e: unknown;
export const c = e instanceof Error ? e.message : "";
export const d = \`\${e}\`;`),
		).toEqual(["error?.message", "error", "e.message", "e"]);
	});

	it("allows messages that are not from errors", () => {
		expect(
			scan(`declare const notice: { message: string };
export const b = notice.message;`),
		).toEqual([]);
	});

	it("rejects a Chinese sentence in any error constructor", () => {
		expect(scan(`export const a = () => new Error("圖片載入失敗");`)).toEqual([
			'new Error("圖片載入失敗")',
		]);
		expect(
			scan(`class UploadError extends Error {
	constructor(readonly kind: string, message: string) {
		super(message);
	}
}
export const a = () => new UploadError("put_failed", "上傳失敗");`),
		).toEqual(['new UploadError("put_failed", "上傳失敗")']);
	});

	it("finds Chinese error sentences in the other front ends", () => {
		for (const directory of ["../admin/src", "../packages/hawkr-api-ts/src"]) {
			expect(
				scanHanErrors(
					fileURLToPath(new URL(`../${directory}`, import.meta.url)),
				),
			).toEqual([]);
		}
		expect(
			collectHanErrors("a.ts", `export const a = new Error("失敗");`),
		).toHaveLength(1);
	});

	it("passes on the website as it is", () => {
		const root = fileURLToPath(new URL("..", import.meta.url));
		expect(collectViolations(projectProgram(root), root)).toEqual([]);
	});
});
