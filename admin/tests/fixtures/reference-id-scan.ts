import { createRequire } from "node:module";
import type * as TS from "typescript-compiler-api";

const ts = createRequire(import.meta.url)(
	"typescript-compiler-api",
) as typeof TS;

const ID_NAME =
	/(?:^|[a-z])(?:[Ss]tore|[Ss]hop|[Ss]eller|[Bb]uyer|[Aa]ccount|[Aa]dmin)Ids?$|^(?:authorId|senderId|reviewerId|(?:decided|created|revoked|approved|completed|marked|reviewed|updated)By)$/u;
const EXEMPT_NAME = /^external/u;
const ENTITY_NAME = /^(?:store|shop|seller|buyer|account|admin|actor)$/iu;
const DISPLAY_ATTRIBUTES = new Set([
	"alt",
	"aria-description",
	"aria-label",
	"description",
	"heading",
	"label",
	"placeholder",
	"removeLabel",
	"subtitle",
	"text",
	"title",
]);
const DISPLAY_PROPERTIES = new Set(["description", "label", "text", "title"]);
const HAN = /\p{Script=Han}/u;

export interface IdLeak {
	line: number;
	text: string;
}

function lastName(node: TS.Expression): string | undefined {
	if (ts.isIdentifier(node)) return node.text;
	if (ts.isPropertyAccessExpression(node)) return node.name.text;
	return undefined;
}

function isReferenceId(node: TS.Expression): boolean {
	const name = lastName(node);
	if (name === undefined || EXEMPT_NAME.test(name)) return false;
	if (ID_NAME.test(name)) return true;
	if (name !== "id" || !ts.isPropertyAccessExpression(node)) return false;
	const owner = lastName(node.expression);
	return owner !== undefined && ENTITY_NAME.test(owner);
}

function printedIds(node: TS.Expression): TS.Expression[] {
	if (isReferenceId(node)) return [node];
	if (
		ts.isParenthesizedExpression(node) ||
		ts.isNonNullExpression(node) ||
		ts.isAsExpression(node)
	)
		return printedIds(node.expression);
	if (ts.isConditionalExpression(node))
		return [...printedIds(node.whenTrue), ...printedIds(node.whenFalse)];
	if (ts.isBinaryExpression(node)) {
		const operator = node.operatorToken.kind;
		if (operator === ts.SyntaxKind.AmpersandAmpersandToken)
			return printedIds(node.right);
		if (
			operator === ts.SyntaxKind.BarBarToken ||
			operator === ts.SyntaxKind.QuestionQuestionToken ||
			operator === ts.SyntaxKind.PlusToken
		)
			return [...printedIds(node.left), ...printedIds(node.right)];
		return [];
	}
	if (ts.isTemplateExpression(node))
		return node.templateSpans.flatMap((span) => printedIds(span.expression));
	if (ts.isArrayLiteralExpression(node))
		return node.elements.flatMap(printedIds);
	if (ts.isCallExpression(node)) {
		if (ts.isIdentifier(node.expression) && node.expression.text === "String")
			return node.arguments.flatMap(printedIds);
		if (
			ts.isPropertyAccessExpression(node.expression) &&
			["join", "toString"].includes(node.expression.name.text)
		)
			return printedIds(node.expression.expression);
	}
	return [];
}

function hasHanText(node: TS.TemplateExpression): boolean {
	return (
		HAN.test(node.head.text) ||
		node.templateSpans.some((span) => HAN.test(span.literal.text))
	);
}

function displayed(node: TS.Node): TS.Expression[] {
	if (ts.isJsxExpression(node) && node.expression) {
		const parent = node.parent;
		if (ts.isJsxElement(parent) || ts.isJsxFragment(parent))
			return printedIds(node.expression);
		if (
			ts.isJsxAttribute(parent) &&
			DISPLAY_ATTRIBUTES.has(parent.name.getText())
		)
			return printedIds(node.expression);
		return [];
	}
	if (ts.isTemplateExpression(node) && hasHanText(node))
		return printedIds(node);
	if (
		ts.isPropertyAssignment(node) &&
		DISPLAY_PROPERTIES.has(node.name.getText())
	)
		return printedIds(node.initializer);
	if (ts.isObjectLiteralExpression(node)) {
		const property = (name: string) =>
			node.properties.find(
				(item): item is TS.PropertyAssignment =>
					ts.isPropertyAssignment(item) && item.name.getText() === name,
			);
		const label = property("label")?.initializer;
		const value = property("value")?.initializer;
		if (label && value && ts.isStringLiteral(label) && HAN.test(label.text))
			return printedIds(value);
	}
	return [];
}

export function scanReferenceIds(fileName: string, source: string): IdLeak[] {
	const file = ts.createSourceFile(
		fileName,
		source,
		ts.ScriptTarget.Latest,
		true,
		fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
	);
	const leaks = new Map<number, IdLeak>();
	const visit = (node: TS.Node) => {
		for (const found of displayed(node))
			leaks.set(found.getStart(file), {
				line: file.getLineAndCharacterOfPosition(found.getStart(file)).line + 1,
				text: found.getText(file),
			});
		ts.forEachChild(node, visit);
	};
	visit(file);
	return [...leaks.values()];
}
