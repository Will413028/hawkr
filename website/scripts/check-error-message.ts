#!/usr/bin/env node

import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";

const SCAN_ROOTS = ["app/", "components/", "features/", "lib/"];
const MESSAGE_PROPERTIES = new Set(["message", "rawMessage"]);
const MESSAGE_ALLOWED: ReadonlySet<string> = new Set([
	"lib/api/auth.ts",
	"lib/api/client.ts",
	"lib/connect/transport.ts",
]);

const HAN = /\p{Script=Han}/u;
const PLAIN_ERRORS = new Set(["Error", "RangeError", "TypeError"]);

export interface Violation {
	file: string;
	line: number;
	text: string;
}

function isScanned(path: string): boolean {
	return (
		SCAN_ROOTS.some((root) => path.startsWith(root)) &&
		!/(^|\/)(__tests__|testing|tests)\//.test(path) &&
		!/\.(test|spec)\.[jt]sx?$/.test(path) &&
		!path.endsWith(".d.ts")
	);
}

function derivesFrom(type: ts.Type, name: string): boolean {
	if (type.symbol?.name === name) return true;
	return (type.getBaseTypes() ?? []).some((base) => derivesFrom(base, name));
}

function leaksMessage(checker: ts.TypeChecker, node: ts.Expression): boolean {
	const type = checker.getNonNullableType(checker.getTypeAtLocation(node));
	const parts = type.isUnion() ? type.types : [type];
	return parts.some((part) => derivesFrom(part, "Error"));
}

function looksLikeError(node: ts.Expression): boolean {
	return ts.isIdentifier(node) && /^(e|e2|err|error|cause)$/.test(node.text);
}

function stringified(node: ts.Node): ts.Expression | undefined {
	if (ts.isTemplateSpan(node)) return node.expression;
	if (
		ts.isCallExpression(node) &&
		ts.isIdentifier(node.expression) &&
		node.expression.text === "String"
	) {
		return node.arguments[0];
	}
	return undefined;
}

function hanSentence(node: ts.Node): string | undefined {
	if (
		!ts.isNewExpression(node) ||
		!ts.isIdentifier(node.expression) ||
		!node.expression.text.endsWith("Error")
	) {
		return undefined;
	}
	for (const argument of node.arguments ?? []) {
		const text =
			ts.isStringLiteralLike(argument) || ts.isTemplateExpression(argument)
				? argument.getText().slice(1, -1)
				: "";
		if (HAN.test(text)) return text;
	}
	return undefined;
}

export function collectHanErrors(file: string, text: string): Violation[] {
	const source = ts.createSourceFile(
		file,
		text,
		ts.ScriptTarget.Latest,
		true,
		file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
	);
	const found: Violation[] = [];
	const visit = (node: ts.Node) => {
		if (hanSentence(node) !== undefined) {
			found.push({
				file,
				line: source.getLineAndCharacterOfPosition(node.getStart()).line + 1,
				text: node.getText(),
			});
		}
		ts.forEachChild(node, visit);
	};
	visit(source);
	return found;
}

export function scanHanErrors(directory: string): Violation[] {
	return ts.sys
		.readDirectory(directory, [".ts", ".tsx"])
		.filter((path) => !/(\.(test|spec)\.tsx?|\.d\.ts|_pb\.ts)$/.test(path))
		.flatMap((path) => collectHanErrors(path, ts.sys.readFile(path) ?? ""));
}

export function collectViolations(
	program: ts.Program,
	root: string,
): Violation[] {
	const checker = program.getTypeChecker();
	const found: Violation[] = [];
	for (const source of program.getSourceFiles()) {
		const file = relative(root, source.fileName).split("\\").join("/");
		if (!isScanned(file)) continue;
		const report = (node: ts.Node) =>
			found.push({
				file,
				line: source.getLineAndCharacterOfPosition(node.getStart()).line + 1,
				text: node.getText(),
			});
		const visit = (node: ts.Node) => {
			if (!MESSAGE_ALLOWED.has(file)) {
				if (
					ts.isPropertyAccessExpression(node) &&
					MESSAGE_PROPERTIES.has(node.name.text) &&
					leaksMessage(checker, node.expression)
				) {
					report(node);
				}
				const value = stringified(node);
				if (
					value &&
					(leaksMessage(checker, value) ||
						(looksLikeError(value) &&
							checker.getTypeAtLocation(value).flags &
								(ts.TypeFlags.Unknown | ts.TypeFlags.Any)))
				) {
					report(value);
				}
			}
			const sentence = hanSentence(node);
			if (sentence !== undefined) {
				report(node);
			}
			ts.forEachChild(node, visit);
		};
		visit(source);
	}
	return found;
}

export function projectProgram(root: string): ts.Program {
	const { config } = ts.readConfigFile(
		join(root, "tsconfig.json"),
		ts.sys.readFile,
	);
	const parsed = ts.parseJsonConfigFileContent(config, ts.sys, root);
	return ts.createProgram(parsed.fileNames, {
		...parsed.options,
		noEmit: true,
	});
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
	const root = join(dirname(fileURLToPath(import.meta.url)), "..");
	const [mode, ...directories] = process.argv.slice(2);
	if (mode !== undefined && (mode !== "--han" || directories.length === 0)) {
		console.error("usage: check-error-message.ts [--han <directory>...]");
		process.exit(2);
	}
	const violations =
		mode === "--han"
			? directories.flatMap((directory) => scanHanErrors(join(root, directory)))
			: collectViolations(projectProgram(root), root);
	if (violations.length > 0) {
		console.error(
			[
				"Error message gate failed: throw a CodedError or a developer message in English; show errors through actionErrorText (lib/connect/error-text.ts).",
				...violations.map((v) => `${v.file}:${v.line}: ${v.text}`),
			].join("\n"),
		);
		process.exit(1);
	}
	console.log("Error message gate passed.");
}
