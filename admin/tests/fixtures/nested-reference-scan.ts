import { createRequire } from "node:module";
import type * as TS from "typescript-compiler-api";

const ts = createRequire(import.meta.url)(
	"typescript-compiler-api",
) as typeof TS;

const INTERACTIVE = new Set(["a", "button", "Link", "Button"]);
const REFERENCES = new Set([
	"StoreReference",
	"AdminReference",
	"AccountReference",
	"BuyerReference",
	"ActorTime",
	"MeasureActor",
	"MeasureSubject",
	"CopyIconButton",
]);

export function scanNestedReferences(file: string, source: string): string[] {
	const root = ts.createSourceFile(
		file,
		source,
		ts.ScriptTarget.Latest,
		true,
		ts.ScriptKind.TSX,
	);
	const found: string[] = [];
	const visit = (node: TS.Node, inside: string | null) => {
		let parent = inside;
		if (ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node)) {
			const tag = (
				ts.isJsxElement(node) ? node.openingElement : node
			).tagName.getText(root);
			if (inside && REFERENCES.has(tag))
				found.push(
					`${file}:${root.getLineAndCharacterOfPosition(node.getStart(root)).line + 1} <${tag}> in <${inside}>`,
				);
			if (INTERACTIVE.has(tag)) parent = tag;
		}
		ts.forEachChild(node, (child) => visit(child, parent));
	};
	visit(root, null);
	return found;
}
