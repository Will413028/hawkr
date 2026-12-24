#!/usr/bin/env node

import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";

const SCAN_ROOTS = ["app/", "components/", "features/", "lib/"];
const MESSAGE_PROPERTIES = new Set(["message", "rawMessage"]);
const USER_FACING = "UserFacingError";

const MESSAGE_ALLOWED: ReadonlySet<string> = new Set([
	"lib/api/auth.ts",
	"lib/api/client.ts",
	"lib/connect/transport.ts",
]);

export const INVARIANT_SENTENCES: ReadonlySet<string> = new Set([
	"fetchPostsPage: storeId 與 tag 不能同時設",
	"沒有 ${kind} 的條款版本",
	"UpdateMyStore 需要店家的 etag",
	"CompleteMyStoreOnboarding 的回應沒有店家",
	"ApplyStore 的回應沒有店家",
	"CloseMyStore 的回應沒有店家",
	"缺少可更新的商店識別碼",
	"開通連結為空",
	"不認得的金流商",
	"開通 client secret 為空",
	"開通的公開金鑰為空",
	"不認得的開通 session",
	"SaveKYCDraft 的回應沒有申請",
	"SubmitKYC 需要申請的 etag",
	"SubmitKYC 的回應沒有申請",
	"CancelKYC 需要申請的 etag",
	"ListMyMeasures 的 next_page_token 沒有前進",
	"GetMyMeasure 的回應沒有措施",
	"SubmitAppeal 的回應沒有措施",
	"RequestRemediation 的回應沒有措施",
	"useDelegatedSession 只能在代行工作區（/adm）之下使用",
	"GetMyDashboard 的回應沒有儀表板",
	"ListMyInquiries 的 next_page_token 沒有前進",
	"GetMyInquiry 的回應沒有詢問",
	"ReplyToInquiry 的回應沒有詢問",
	"不認得的聯絡信箱來源",
	"聯絡信箱為空",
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
	return parts.some(
		(part) => derivesFrom(part, "Error") && !derivesFrom(part, USER_FACING),
	);
}

function wrapsForUser(node: ts.Node): boolean {
	return (
		ts.isNewExpression(node.parent) &&
		ts.isIdentifier(node.parent.expression) &&
		node.parent.expression.text === USER_FACING
	);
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
		!PLAIN_ERRORS.has(node.expression.text)
	) {
		return undefined;
	}
	const argument = node.arguments?.[0];
	if (!argument) return undefined;
	const text =
		ts.isStringLiteralLike(argument) || ts.isTemplateExpression(argument)
			? argument.getText().slice(1, -1)
			: "";
	return HAN.test(text) ? text : undefined;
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
					!wrapsForUser(node) &&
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
			if (sentence !== undefined && !INVARIANT_SENTENCES.has(sentence)) {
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
	const violations = collectViolations(projectProgram(root), root);
	if (violations.length > 0) {
		console.error(
			[
				"Error message gate failed: show errors through actionErrorText (lib/connect/error-text.ts); throw UserFacingError for a sentence meant for the user.",
				...violations.map((v) => `${v.file}:${v.line}: ${v.text}`),
			].join("\n"),
		);
		process.exit(1);
	}
	console.log("Error message gate passed.");
}
