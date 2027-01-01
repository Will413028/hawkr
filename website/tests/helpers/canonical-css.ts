import assert from "node:assert/strict";
import type { ChildNode, Root } from "postcss";

export function canonicalText(text: string): string {
	return text
		.replace(/\s+/g, " ")
		.replace(/\s*,\s*/g, ", ")
		.replace(/\(\s+/g, "(")
		.replace(/\s+\)/g, ")")
		.trim();
}

export function canonicalNode(node: Root | ChildNode): unknown {
	const children = () =>
		"nodes" in node
			? (node.nodes ?? [])
					.filter((child) => child.type !== "comment")
					.map(canonicalNode)
			: [];
	if (node.type === "root") return ["root", ...children()];
	if (node.type === "rule")
		return ["rule", canonicalText(node.selector), ...children()];
	if (node.type === "atrule")
		return ["atrule", node.name, canonicalText(node.params), ...children()];
	if (node.type === "decl")
		return [
			"decl",
			node.prop,
			canonicalText(node.value),
			Boolean(node.important),
		];
	assert.fail(`Unsupported CSS AST node: ${node.type}`);
}
