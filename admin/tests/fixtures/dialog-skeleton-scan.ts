import { createRequire } from "node:module";
import type * as TS from "typescript-compiler-api";

const ts = createRequire(import.meta.url)(
	"typescript-compiler-api",
) as typeof TS;

const SKELETON_CLASS =
	/^(?:[a-z0-9]+-)*(?:modal|dialog)-(?:overlay|content|backdrop)(?:--[\w-]+)?$|^modal-(?:header|body|footer|close)(?:--[\w-]+)?$|^adm-operation-dialog(?:-(?:overlay|header|body|close))?(?:--[\w-]+)?$/u;

const CSS_SKELETON_CLASS =
	/^(?:[a-z0-9]+-)*(?:modal|dialog)-(?:overlay|content|backdrop)(?:--[\w-]+)?$|^modal(?:-[\w-]+)?$|^adm-operation-dialog(?:-[\w-]+)?$/u;

const EXEMPT_ATTRIBUTE_NAME = "data-modal-exempt";

const DIALOG_ROLE = /^(?:alert)?dialog$/u;

const HOOKS = new Set([
	"useEscapeKey",
	"useFocusTrap",
	"useModalIsolation",
	"useModalStack",
	"ModalParentContext",
	"subscribeModalStack",
	"getTopModalOverlay",
]);

export interface Finding {
	kind: "role" | "aria-modal" | "class" | "hook" | "native-dialog" | "exempt";
	detail: string;
	line: number;
}

let constStrings = new Map<string, TS.Expression>();

function stringsOf(node: TS.Node): string[] {
	if (ts.isStringLiteralLike(node)) return [node.text];
	if (ts.isIdentifier(node)) {
		const init = constStrings.get(node.text);
		if (!init) return [];
		constStrings.delete(node.text);
		try {
			return stringsOf(init);
		} finally {
			constStrings.set(node.text, init);
		}
	}
	if (ts.isTemplateExpression(node)) {
		return [
			node.head.text,
			...node.templateSpans.flatMap((s) => [
				...stringsOf(s.expression),
				s.literal.text,
			]),
		];
	}
	if (ts.isBinaryExpression(node)) {
		if (node.operatorToken.kind === ts.SyntaxKind.PlusToken) {
			const left = stringsOf(node.left);
			const right = stringsOf(node.right);
			if (left.length === 1 && right.length === 1) return [left[0] + right[0]];
		}
		return [...stringsOf(node.left), ...stringsOf(node.right)];
	}
	if (ts.isConditionalExpression(node)) {
		return [...stringsOf(node.whenTrue), ...stringsOf(node.whenFalse)];
	}
	if (
		ts.isParenthesizedExpression(node) ||
		ts.isAsExpression(node) ||
		ts.isNonNullExpression(node) ||
		ts.isSatisfiesExpression(node)
	) {
		return stringsOf(node.expression);
	}
	if (ts.isJsxExpression(node) && node.expression)
		return stringsOf(node.expression);
	if (ts.isCallExpression(node) || ts.isArrayLiteralExpression(node)) {
		const items = ts.isCallExpression(node) ? node.arguments : node.elements;
		return items.flatMap((item) => stringsOf(item));
	}
	if (ts.isObjectLiteralExpression(node)) {
		return node.properties.flatMap((p) => {
			if (ts.isPropertyAssignment(p)) {
				return [...stringsOf(p.name), ...stringsOf(p.initializer)];
			}
			return [];
		});
	}
	if (ts.isComputedPropertyName(node)) return stringsOf(node.expression);
	return [];
}

function propertyName(name: TS.PropertyName | TS.JsxAttributeName): string {
	if (ts.isIdentifier(name) || ts.isStringLiteralLike(name)) return name.text;
	if (ts.isJsxNamespacedName(name)) return name.getText();
	return "";
}

function classTokens(strings: string[]): string[] {
	return strings
		.flatMap((s) => s.split(/\s+/u))
		.filter((t) => SKELETON_CLASS.test(t));
}

export function scanSource(fileName: string, text: string): Finding[] {
	const source = ts.createSourceFile(
		fileName,
		text,
		ts.ScriptTarget.Latest,
		true,
		fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
	);
	constStrings = new Map();
	const collect = (node: TS.Node) => {
		if (
			ts.isVariableDeclaration(node) &&
			ts.isIdentifier(node.name) &&
			node.initializer &&
			ts.isVariableDeclarationList(node.parent) &&
			node.parent.flags & ts.NodeFlags.Const
		) {
			constStrings.set(node.name.text, node.initializer);
		}
		ts.forEachChild(node, collect);
	};
	collect(source);
	const findings: Finding[] = [];
	const add = (kind: Finding["kind"], detail: string, node: TS.Node) => {
		findings.push({
			kind,
			detail,
			line: source.getLineAndCharacterOfPosition(node.getStart()).line + 1,
		});
	};
	const checkRole = (valueNode: TS.Node, at: TS.Node) => {
		for (const s of stringsOf(valueNode)) {
			if (DIALOG_ROLE.test(s.trim())) add("role", s.trim(), at);
		}
	};

	const visit = (node: TS.Node) => {
		if (ts.isJsxAttribute(node)) {
			const name = propertyName(node.name);
			if (name === "aria-modal" || name === "ariaModal") {
				add("aria-modal", name, node);
			}
			if (name === "role" && node.initializer)
				checkRole(node.initializer, node);
		}
		if (
			ts.isPropertyAssignment(node) ||
			ts.isShorthandPropertyAssignment(node)
		) {
			const name = propertyName(node.name);
			if (name === "aria-modal" || name === "ariaModal") {
				add("aria-modal", name, node);
			}
			if (name === "role" && ts.isPropertyAssignment(node)) {
				checkRole(node.initializer, node);
			}
		}
		if (
			ts.isCallExpression(node) &&
			ts.isPropertyAccessExpression(node.expression) &&
			node.expression.name.text === "setAttribute" &&
			node.arguments.length >= 2
		) {
			const attr = stringsOf(node.arguments[0]);
			if (attr.includes("aria-modal")) add("aria-modal", "setAttribute", node);
			if (attr.includes("role")) checkRole(node.arguments[1], node);
		}
		if (ts.isCallExpression(node)) {
			const callee = node.expression;
			if (ts.isIdentifier(callee) && HOOKS.has(callee.text)) {
				add("hook", callee.text, node);
			}
			if (
				ts.isPropertyAccessExpression(callee) &&
				HOOKS.has(callee.name.text)
			) {
				add("hook", callee.name.text, node);
			}
			if (
				ts.isPropertyAccessExpression(callee) &&
				callee.name.text === "showModal"
			) {
				add("native-dialog", "showModal", node);
			}
		}
		if (ts.isPropertyAccessExpression(node) && HOOKS.has(node.name.text)) {
			add("hook", node.name.text, node);
		}
		if (ts.isImportSpecifier(node)) {
			const imported = (node.propertyName ?? node.name).text;
			if (HOOKS.has(imported)) add("hook", imported, node);
			if (imported === "MODAL_EXEMPT_ATTRIBUTE") {
				add("exempt", imported, node);
			}
		}
		if (ts.isIdentifier(node) && node.text === "MODAL_EXEMPT_ATTRIBUTE") {
			add("exempt", node.text, node);
		}
		if (ts.isJsxOpeningLikeElement(node)) {
			const tag = node.tagName;
			if (ts.isIdentifier(tag) && tag.text === "dialog") {
				add("native-dialog", "<dialog>", node);
			}
		}
		if (ts.isStringLiteralLike(node) && node.text === EXEMPT_ATTRIBUTE_NAME) {
			add("exempt", EXEMPT_ATTRIBUTE_NAME, node);
		}
		if (
			ts.isJsxAttribute(node) &&
			propertyName(node.name) === EXEMPT_ATTRIBUTE_NAME
		) {
			add("exempt", EXEMPT_ATTRIBUTE_NAME, node);
		}
		if (
			ts.isStringLiteralLike(node) ||
			ts.isTemplateExpression(node) ||
			(ts.isBinaryExpression(node) &&
				node.operatorToken.kind === ts.SyntaxKind.PlusToken)
		) {
			for (const token of classTokens(stringsOf(node))) {
				add("class", token, node);
			}
		}
		ts.forEachChild(node, visit);
	};
	visit(source);
	const seen = new Set<string>();
	return findings.filter((f) => {
		const key = `${f.kind}|${f.detail}|${f.line}`;
		if (seen.has(key)) return false;
		seen.add(key);
		return true;
	});
}

export function scanCss(text: string): string[] {
	const stripped = text.replace(/\/\*[\s\S]*?\*\//gu, "");
	const found = new Set<string>();
	for (const m of stripped.matchAll(/\.([A-Za-z_][\w-]*)/gu)) {
		if (CSS_SKELETON_CLASS.test(m[1])) found.add(m[1]);
	}
	return [...found].sort();
}
