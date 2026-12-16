import {
	existsSync,
	readdirSync,
	readFileSync,
	statSync,
	writeFileSync,
} from "node:fs";
import { dirname, join, relative, resolve as resolvePath } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript-compiler-api";

export interface ManifestEnum {
	name: string;
	tsName?: string;
	tsModule?: string;
	inCatalog: boolean;
	serverOwned: boolean;
}

export type Form =
	| "if"
	| "else"
	| "ternary"
	| "and"
	| "or"
	| "guard"
	| "case"
	| "key"
	| "pair";

export const REPORT_FORMS: ReadonlySet<Form> = new Set<Form>([
	"case",
	"key",
	"pair",
]);

export interface Hit {
	file: string;

	line: number;
	rule: "E";
	form: Form;

	enumName: string;
	member: string;
}

export type ConstResolver = (
	spec: string,
	fromFile: string,
) => ReadonlySet<string> | undefined;

const HAN = /[㐀-䶿一-鿿豈-﫿]/;
const API_GEN_PREFIX = "@hawkr/api/gen/";
const UNSPECIFIED = /UNSPECIFIED$/;

const EXCLUDED_DIRS = new Set([
	"node_modules",
	".next",
	".open-next",
	".wrangler",
	".turbo",
	"dist",
	"build",
	"coverage",
	"gen",
	"codemeta",
	"tests",
	"__tests__",
	"e2e",
	".git",
]);

export function loadManifest(): ManifestEnum[] {
	const path = join(
		dirname(fileURLToPath(import.meta.url)),
		"../src/enum-manifest.gen.json",
	);
	return (JSON.parse(readFileSync(path, "utf8")) as { enums: ManifestEnum[] })
		.enums;
}

function isTestFile(name: string): boolean {
	return /\.(test|spec)\.[cm]?[tj]sx?$/.test(name) || name.endsWith(".gen.ts");
}

function listSources(dir: string): string[] {
	const out: string[] = [];
	for (const entry of readdirSync(dir)) {
		const full = join(dir, entry);
		const st = statSync(full);
		if (st.isDirectory()) {
			if (!EXCLUDED_DIRS.has(entry)) out.push(...listSources(full));
			continue;
		}
		if (!/\.(ts|tsx)$/.test(entry) || entry.endsWith(".d.ts")) continue;
		if (isTestFile(entry)) continue;
		out.push(full);
	}
	return out.sort();
}

function parse(fileName: string, text: string): ts.SourceFile {
	return ts.createSourceFile(
		fileName,
		text,
		ts.ScriptTarget.Latest,
		true,
		fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
	);
}

function isHanLiteral(n: ts.Node): boolean {
	return (
		(ts.isStringLiteral(n) ||
			ts.isNoSubstitutionTemplateLiteral(n) ||
			ts.isTemplateHead(n) ||
			ts.isTemplateMiddle(n) ||
			ts.isTemplateTail(n) ||
			ts.isJsxText(n)) &&
		HAN.test(n.text)
	);
}

function containsHanLiteral(node: ts.Node): boolean {
	let found = false;
	const visit = (n: ts.Node): void => {
		if (found) return;
		if (isHanLiteral(n)) {
			found = true;
			return;
		}
		ts.forEachChild(n, visit);
	};
	visit(node);
	return found;
}

function isHanStringInit(e: ts.Expression | undefined): boolean {
	if (!e) return false;
	const cur = stripWrappers(e);
	return (
		(ts.isStringLiteral(cur) ||
			ts.isNoSubstitutionTemplateLiteral(cur) ||
			ts.isTemplateExpression(cur)) &&
		containsHanLiteral(cur)
	);
}

function isFunctionLike(n: ts.Node): n is ts.FunctionLikeDeclaration {
	return (
		ts.isArrowFunction(n) ||
		ts.isFunctionExpression(n) ||
		ts.isFunctionDeclaration(n) ||
		ts.isMethodDeclaration(n) ||
		ts.isGetAccessorDeclaration(n) ||
		ts.isSetAccessorDeclaration(n) ||
		ts.isConstructorDeclaration(n)
	);
}

export function exportedHanConsts(
	fileName: string,
	text: string,
): ReadonlySet<string> {
	const names = new Set<string>();
	const local = new Set<string>();
	const sf = parse(fileName, text);
	for (const st of sf.statements) {
		if (
			!ts.isVariableStatement(st) ||
			!(st.declarationList.flags & ts.NodeFlags.Const)
		) {
			continue;
		}
		const exported = st.modifiers?.some(
			(m) => m.kind === ts.SyntaxKind.ExportKeyword,
		);
		for (const d of st.declarationList.declarations) {
			if (ts.isIdentifier(d.name) && isHanStringInit(d.initializer)) {
				local.add(d.name.text);
				if (exported) names.add(d.name.text);
			}
		}
	}
	for (const st of sf.statements) {
		if (
			ts.isExportDeclaration(st) &&
			!st.moduleSpecifier &&
			st.exportClause &&
			ts.isNamedExports(st.exportClause)
		) {
			for (const el of st.exportClause.elements) {
				if (local.has((el.propertyName ?? el.name).text))
					names.add(el.name.text);
			}
		}
	}
	return names;
}

function bindsName(b: ts.BindingName, name: string): boolean {
	if (ts.isIdentifier(b)) return b.text === name;
	return b.elements.some(
		(el) => !ts.isOmittedExpression(el) && bindsName(el.name, name),
	);
}

type VarInfo = { init: ts.Expression | undefined } | "shadow";

export function scanSource(
	fileName: string,
	text: string,
	manifest: readonly ManifestEnum[],
	consts?: ConstResolver,
): Hit[] {
	const sf = parse(fileName, text);
	const byModuleName = new Map<string, ManifestEnum>();
	for (const e of manifest) {
		if (e.tsModule && e.tsName)
			byModuleName.set(`${e.tsModule}#${e.tsName}`, e);
	}
	const locals = new Map<string, ManifestEnum>();
	const namespaces = new Map<string, string>();
	const importedConsts = new Set<string>();
	const translatorFactories = new Set<string>();
	const translatorNamespaces = new Set<string>();
	for (const stmt of sf.statements) {
		if (
			ts.isImportDeclaration(stmt) &&
			ts.isStringLiteral(stmt.moduleSpecifier) &&
			(stmt.moduleSpecifier.text === "next-intl" ||
				stmt.moduleSpecifier.text === "next-intl/server") &&
			stmt.importClause?.namedBindings &&
			ts.isNamespaceImport(stmt.importClause.namedBindings)
		) {
			translatorNamespaces.add(stmt.importClause.namedBindings.name.text);
		} else if (
			ts.isImportDeclaration(stmt) &&
			ts.isStringLiteral(stmt.moduleSpecifier) &&
			(stmt.moduleSpecifier.text === "next-intl" ||
				stmt.moduleSpecifier.text === "next-intl/server") &&
			stmt.importClause?.namedBindings &&
			ts.isNamedImports(stmt.importClause.namedBindings)
		) {
			for (const el of stmt.importClause.namedBindings.elements) {
				if (
					["useTranslations", "getTranslations", "createTranslator"].includes(
						(el.propertyName ?? el.name).text,
					)
				)
					translatorFactories.add(el.name.text);
			}
		}
	}
	for (const stmt of sf.statements) {
		if (
			!ts.isImportDeclaration(stmt) ||
			!ts.isStringLiteral(stmt.moduleSpecifier)
		)
			continue;
		const spec = stmt.moduleSpecifier.text;
		const bindings = stmt.importClause?.namedBindings;
		if (!bindings) continue;
		if (!spec.startsWith(API_GEN_PREFIX)) {
			if (!ts.isNamedImports(bindings)) continue;
			const exported = consts?.(spec, fileName);
			if (!exported) continue;
			for (const el of bindings.elements) {
				if (exported.has((el.propertyName ?? el.name).text))
					importedConsts.add(el.name.text);
			}
			continue;
		}
		if (ts.isNamespaceImport(bindings)) {
			namespaces.set(bindings.name.text, spec);
			continue;
		}
		for (const el of bindings.elements) {
			const imported = (el.propertyName ?? el.name).text;
			const e = byModuleName.get(`${spec}#${imported}`);
			if (e) locals.set(el.name.text, e);
		}
	}
	if (locals.size === 0 && namespaces.size === 0) return [];

	interface Sel {
		e: ManifestEnum;
		member: string;
		node: ts.Node;
	}

	const select = (expr: ts.Expression): Sel | undefined => {
		const x = stripWrappers(expr);
		if (!ts.isPropertyAccessExpression(x)) return undefined;
		const member = x.name.text;
		if (UNSPECIFIED.test(member)) return undefined;
		const base = x.expression;
		if (ts.isIdentifier(base)) {
			const e = locals.get(base.text);
			return e ? { e, member, node: x } : undefined;
		}
		if (
			ts.isPropertyAccessExpression(base) &&
			ts.isIdentifier(base.expression)
		) {
			const spec = namespaces.get(base.expression.text);
			const e = spec
				? byModuleName.get(`${spec}#${base.name.text}`)
				: undefined;
			return e ? { e, member, node: x } : undefined;
		}
		return undefined;
	};

	const lookupVar = (id: ts.Identifier): VarInfo | undefined => {
		const name = id.text;
		const pos = id.getStart(sf);
		for (let n: ts.Node | undefined = id.parent; n; n = n.parent) {
			if (
				(isFunctionLike(n) &&
					n.parameters.some((p) => bindsName(p.name, name))) ||
				(ts.isCatchClause(n) &&
					n.variableDeclaration &&
					bindsName(n.variableDeclaration.name, name))
			) {
				return "shadow";
			}
			const stmts =
				ts.isBlock(n) ||
				ts.isSourceFile(n) ||
				ts.isModuleBlock(n) ||
				ts.isCaseClause(n) ||
				ts.isDefaultClause(n)
					? n.statements
					: undefined;
			if (!stmts) continue;
			for (const st of stmts) {
				if (!ts.isVariableStatement(st)) continue;
				if (!ts.isSourceFile(n) && st.end > pos) continue;
				for (const d of st.declarationList.declarations) {
					if (!bindsName(d.name, name)) continue;
					return ts.isIdentifier(d.name) &&
						st.declarationList.flags & ts.NodeFlags.Const
						? { init: d.initializer }
						: "shadow";
				}
			}
		}
		return undefined;
	};

	const isReference = (id: ts.Identifier): boolean => {
		const p = id.parent;
		if (ts.isPropertyAccessExpression(p) && p.name === id) return false;
		if (ts.isQualifiedName(p) && p.right === id) return false;
		if (ts.isBindingElement(p) && p.propertyName === id) return false;
		if (ts.isTypeReferenceNode(p)) return false;
		if (
			(ts.isPropertyAssignment(p) ||
				ts.isPropertyDeclaration(p) ||
				ts.isPropertySignature(p) ||
				ts.isMethodDeclaration(p) ||
				ts.isEnumMember(p) ||
				ts.isJsxAttribute(p) ||
				ts.isVariableDeclaration(p) ||
				ts.isParameter(p) ||
				ts.isBindingElement(p) ||
				ts.isFunctionDeclaration(p) ||
				ts.isImportSpecifier(p) ||
				ts.isExportSpecifier(p)) &&
			p.name === id
		) {
			return false;
		}
		return true;
	};

	const isHanConst = (id: ts.Identifier): boolean => {
		const v = lookupVar(id);
		if (v === "shadow") return false;
		if (v) return isHanStringInit(v.init);
		return importedConsts.has(id.text);
	};

	const isObjectConstText = (n: ts.Node): boolean => {
		let obj: ts.Expression;
		let prop: string | undefined;
		if (ts.isPropertyAccessExpression(n)) {
			obj = n.expression;
			prop = n.name.text;
		} else if (
			ts.isElementAccessExpression(n) &&
			ts.isStringLiteralLike(n.argumentExpression)
		) {
			obj = n.expression;
			prop = n.argumentExpression.text;
		} else {
			return false;
		}
		if (!ts.isIdentifier(obj)) return false;
		const v = lookupVar(obj);
		if (!v || v === "shadow" || !v.init) return false;
		const init = stripWrappers(v.init);
		if (!ts.isObjectLiteralExpression(init)) return false;
		return init.properties.some(
			(p) =>
				ts.isPropertyAssignment(p) &&
				(ts.isIdentifier(p.name) || ts.isStringLiteralLike(p.name)) &&
				p.name.text === prop &&
				containsHanLiteral(p.initializer),
		);
	};

	const isTranslatorFactoryCall = (e: ts.Expression): boolean => {
		let x = stripWrappers(e);
		while (ts.isAwaitExpression(x)) x = stripWrappers(x.expression);
		if (!ts.isCallExpression(x)) return false;
		const callee = stripWrappers(x.expression);
		if (ts.isIdentifier(callee))
			return (
				translatorFactories.has(callee.text) && lookupVar(callee) === undefined
			);
		return (
			ts.isPropertyAccessExpression(callee) &&
			ts.isIdentifier(callee.expression) &&
			translatorNamespaces.has(callee.expression.text) &&
			lookupVar(callee.expression) === undefined &&
			["useTranslations", "getTranslations", "createTranslator"].includes(
				callee.name.text,
			)
		);
	};

	const isTranslatorCall = (n: ts.Node): boolean => {
		if (!ts.isCallExpression(n)) return false;
		let callee = stripWrappers(n.expression);
		if (
			ts.isPropertyAccessExpression(callee) &&
			["rich", "markup", "raw"].includes(callee.name.text)
		) {
			callee = stripWrappers(callee.expression);
		}
		if (ts.isIdentifier(callee)) {
			const v = lookupVar(callee);
			return (
				!!v && v !== "shadow" && !!v.init && isTranslatorFactoryCall(v.init)
			);
		}
		return isTranslatorFactoryCall(callee);
	};

	const hasText = (node: ts.Node | undefined, shallow = false): boolean => {
		if (!node) return false;
		let found = false;
		const visit = (n: ts.Node): void => {
			if (found) return;
			if (shallow && isFunctionLike(n)) return;
			if (
				isHanLiteral(n) ||
				isTranslatorCall(n) ||
				(ts.isIdentifier(n) && isReference(n) && isHanConst(n)) ||
				isObjectConstText(n)
			) {
				found = true;
				return;
			}
			ts.forEachChild(n, visit);
		};
		visit(node);
		return found;
	};

	const isNullish = (e: ts.Expression): boolean => {
		const x = stripWrappers(e);
		return (
			x.kind === ts.SyntaxKind.NullKeyword ||
			(ts.isIdentifier(x) && x.text === "undefined")
		);
	};

	const isEq = (k: ts.SyntaxKind): boolean =>
		k === ts.SyntaxKind.EqualsEqualsEqualsToken ||
		k === ts.SyntaxKind.EqualsEqualsToken;
	const isNe = (k: ts.SyntaxKind): boolean =>
		k === ts.SyntaxKind.ExclamationEqualsEqualsToken ||
		k === ts.SyntaxKind.ExclamationEqualsToken;

	const collectionOf = (
		e: ts.Expression,
		depth = 0,
	): ts.ArrayLiteralExpression | undefined => {
		let x = stripWrappers(e);
		if (ts.isNewExpression(x) && x.arguments?.length) {
			x = stripWrappers(x.arguments[0] as ts.Expression);
		}
		if (ts.isArrayLiteralExpression(x)) return x;
		if (ts.isIdentifier(x) && depth < 4) {
			const v = lookupVar(x);
			if (v && v !== "shadow" && v.init) return collectionOf(v.init, depth + 1);
		}
		return undefined;
	};

	const implied = (
		expr: ts.Expression,
		pol: boolean,
		depth = 0,
		membership = true,
	): Sel[] => {
		if (depth > 8) return [];
		const c = stripWrappers(expr);
		if (
			ts.isPrefixUnaryExpression(c) &&
			c.operator === ts.SyntaxKind.ExclamationToken
		) {
			return implied(c.operand, !pol, depth + 1, membership);
		}
		if (ts.isBinaryExpression(c)) {
			const k = c.operatorToken.kind;
			if (k === ts.SyntaxKind.AmpersandAmpersandToken) {
				return pol
					? [
							...implied(c.left, true, depth + 1, membership),
							...implied(c.right, true, depth + 1, membership),
						]
					: [];
			}
			if (k === ts.SyntaxKind.BarBarToken) {
				return pol
					? []
					: [
							...implied(c.left, false, depth + 1, membership),
							...implied(c.right, false, depth + 1, membership),
						];
			}
			if (isEq(k) || isNe(k)) {
				const other = isNullish(c.right)
					? c.left
					: isNullish(c.left)
						? c.right
						: undefined;
				if (other) {
					const o = stripWrappers(other);
					const v = ts.isIdentifier(o) ? lookupVar(o) : undefined;
					const init =
						v && v !== "shadow" && v.init ? stripWrappers(v.init) : undefined;
					return isNe(k) === pol && init && ts.isConditionalExpression(init)
						? implied(o, true, depth + 1, membership)
						: [];
				}
				if (isEq(k) !== pol) return [];
				const s = select(c.left) ?? select(c.right);
				return s ? [s] : [];
			}
			return [];
		}
		if (
			ts.isCallExpression(c) &&
			ts.isPropertyAccessExpression(c.expression) &&
			(c.expression.name.text === "includes" ||
				c.expression.name.text === "has")
		) {
			if (!pol || !membership) return [];
			const rcv = collectionOf(c.expression.expression);
			if (!rcv) return [];
			return rcv.elements.flatMap((el) => {
				const s = select(el);
				return s ? [s] : [];
			});
		}
		if (ts.isIdentifier(c)) {
			const v = lookupVar(c);
			if (!v || v === "shadow" || !v.init) return [];
			const init = stripWrappers(v.init);
			if (ts.isConditionalExpression(init)) {
				if (!pol) return [];
				if (isNullish(init.whenFalse))
					return implied(init.condition, true, depth + 1, membership);
				if (isNullish(init.whenTrue))
					return implied(init.condition, false, depth + 1, membership);
				return [];
			}
			return implied(init, pol, depth + 1, membership);
		}
		return [];
	};

	const hits: Hit[] = [];
	const seen = new Set<string>();

	const emit = (
		sels: readonly Sel[],
		regions: readonly (ts.Node | undefined)[],
		form: Form,
		shallow = false,
	): void => {
		if (sels.length === 0) return;
		if (!regions.some((r) => hasText(r, shallow))) return;
		for (const s of sels) {
			const line =
				sf.getLineAndCharacterOfPosition(s.node.getStart(sf)).line + 1;
			const key = `${line}:${form}:${s.e.name}.${s.member}`;
			if (seen.has(key)) continue;
			seen.add(key);
			hits.push({
				file: fileName,
				line,
				rule: "E",
				form,
				enumName: s.e.name,
				member: s.member,
			});
		}
	};

	const exits = (s: ts.Statement): boolean => {
		const last = ts.isBlock(s) ? s.statements[s.statements.length - 1] : s;
		return (
			!!last &&
			(ts.isReturnStatement(last) ||
				ts.isThrowStatement(last) ||
				ts.isBreakStatement(last) ||
				ts.isContinueStatement(last))
		);
	};

	const selectors = (
		items: readonly ts.Node[],
		valueExpr: (n: ts.Node) => ts.Expression | undefined,
	): Sel[] =>
		items.flatMap((n) => {
			const v = valueExpr(n);
			const s = v ? select(v) : undefined;
			return s ? [s] : [];
		});

	const pair = (
		items: readonly ts.Node[],
		valueExpr: (n: ts.Node) => ts.Expression | undefined,
	): void => {
		const sels = selectors(items, valueExpr);
		if (sels.length === 0) return;
		const others = items.filter((n) => {
			const v = valueExpr(n);
			return !(v && select(v));
		});
		emit(sels, others, "pair", true);
	};

	const visit = (n: ts.Node): void => {
		if (ts.isIfStatement(n)) {
			emit(implied(n.expression, true), [n.thenStatement], "if");
			emit(implied(n.expression, false), [n.elseStatement], "else");
			const p = n.parent;
			if (
				!n.elseStatement &&
				exits(n.thenStatement) &&
				(ts.isBlock(p) ||
					ts.isSourceFile(p) ||
					ts.isModuleBlock(p) ||
					ts.isCaseClause(p) ||
					ts.isDefaultClause(p))
			) {
				const after = p.statements.slice(p.statements.indexOf(n) + 1);
				emit(implied(n.expression, false, 0, false), after, "guard");
			}
		}
		if (ts.isConditionalExpression(n)) {
			emit(implied(n.condition, true), [n.whenTrue], "ternary");
			emit(implied(n.condition, false), [n.whenFalse], "ternary");
		}
		if (ts.isBinaryExpression(n)) {
			if (n.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken)
				emit(implied(n.left, true), [n.right], "and");
			if (n.operatorToken.kind === ts.SyntaxKind.BarBarToken)
				emit(implied(n.left, false), [n.right], "or");
		}
		if (ts.isCaseBlock(n)) {
			const onTrue =
				stripWrappers(n.parent.expression).kind === ts.SyntaxKind.TrueKeyword;
			let pending: Sel[] = [];
			for (const clause of n.clauses) {
				if (ts.isDefaultClause(clause)) {
					pending = [];
					continue;
				}
				const direct = select(clause.expression);
				if (direct) pending.push(direct);
				else if (onTrue) pending.push(...implied(clause.expression, true));
				if (clause.statements.length === 0) continue;
				emit(pending, clause.statements, "case");
				pending = [];
			}
		}
		if (ts.isPropertyAssignment(n) && ts.isComputedPropertyName(n.name)) {
			const s = select(n.name.expression);
			if (s) emit([s], [n.initializer], "key");
		}
		if (ts.isObjectLiteralExpression(n)) {
			pair(n.properties, (p) =>
				ts.isPropertyAssignment(p) ? p.initializer : undefined,
			);
		}
		if (ts.isArrayLiteralExpression(n)) {
			pair(n.elements, (e) => (ts.isExpression(e) ? e : undefined));
		}
		if ((ts.isCallExpression(n) || ts.isNewExpression(n)) && n.arguments) {
			pair(n.arguments, (a) => (ts.isExpression(a) ? a : undefined));
		}
		if (ts.isJsxElement(n) || ts.isJsxSelfClosingElement(n)) {
			const attrs = (ts.isJsxElement(n) ? n.openingElement : n).attributes
				.properties;
			const valueExpr = (a: ts.Node): ts.Expression | undefined =>
				ts.isJsxAttribute(a) &&
				a.initializer &&
				ts.isJsxExpression(a.initializer)
					? a.initializer.expression
					: undefined;
			const sels = selectors(attrs, valueExpr);
			if (sels.length > 0) {
				const others: ts.Node[] = attrs.filter((a) => {
					const v = valueExpr(a);
					return !(v && select(v));
				});
				if (ts.isJsxElement(n)) {
					for (const c of n.children) {
						if (ts.isJsxText(c)) others.push(c);
						else if (ts.isJsxExpression(c) && c.expression) {
							const x = stripWrappers(c.expression);
							if (
								ts.isStringLiteral(x) ||
								ts.isNoSubstitutionTemplateLiteral(x) ||
								ts.isTemplateExpression(x) ||
								ts.isIdentifier(x)
							)
								others.push(c);
						}
					}
				}
				emit(sels, others, "pair", true);
			}
		}
		ts.forEachChild(n, visit);
	};
	visit(sf);
	return hits;
}

export interface FallbackHit {
	file: string;
	line: number;
}

function stripWrappers(e: ts.Expression): ts.Expression {
	let cur = e;
	while (
		ts.isParenthesizedExpression(cur) ||
		ts.isNonNullExpression(cur) ||
		ts.isAsExpression(cur) ||
		ts.isSatisfiesExpression(cur)
	) {
		cur = cur.expression;
	}
	return cur;
}

function isLiteralText(e: ts.Expression): boolean {
	const cur = stripWrappers(e);
	if (
		ts.isStringLiteral(cur) ||
		ts.isNoSubstitutionTemplateLiteral(cur) ||
		ts.isTemplateExpression(cur)
	) {
		return true;
	}
	if (ts.isConditionalExpression(cur)) {
		return isLiteralText(cur.whenTrue) || isLiteralText(cur.whenFalse);
	}
	if (ts.isBinaryExpression(cur)) {
		return isLiteralText(cur.left) || isLiteralText(cur.right);
	}
	return false;
}

function isUserMessageCall(call: ts.CallExpression): boolean {
	const callee = call.expression;
	return (
		(ts.isIdentifier(callee) && callee.text === "userMessage") ||
		(ts.isPropertyAccessExpression(callee) &&
			callee.name.text === "userMessage")
	);
}

function hasUserMessageOperand(e: ts.Expression): boolean {
	const cur = stripWrappers(e);
	if (ts.isCallExpression(cur)) return isUserMessageCall(cur);
	if (
		ts.isBinaryExpression(cur) &&
		(cur.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken ||
			cur.operatorToken.kind === ts.SyntaxKind.BarBarToken ||
			cur.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken)
	) {
		return hasUserMessageOperand(cur.left) || hasUserMessageOperand(cur.right);
	}
	return false;
}

function messageKindTest(e: ts.Expression): { negated: boolean } | undefined {
	const cur = stripWrappers(e);
	if (!ts.isBinaryExpression(cur)) return undefined;
	const op = cur.operatorToken.kind;
	const eq =
		op === ts.SyntaxKind.EqualsEqualsEqualsToken ||
		op === ts.SyntaxKind.EqualsEqualsToken;
	const ne =
		op === ts.SyntaxKind.ExclamationEqualsEqualsToken ||
		op === ts.SyntaxKind.ExclamationEqualsToken;
	if (!eq && !ne) return undefined;
	const isMessage = (x: ts.Expression) => {
		const v = stripWrappers(x);
		return ts.isStringLiteral(v) && v.text === "message";
	};
	const isKind = (x: ts.Expression) => {
		const v = stripWrappers(x);
		return ts.isPropertyAccessExpression(v) && v.name.text === "kind";
	};
	const matched =
		(isKind(cur.left) && isMessage(cur.right)) ||
		(isMessage(cur.left) && isKind(cur.right));
	return matched ? { negated: ne } : undefined;
}

export function scanFallbacks(fileName: string, text: string): FallbackHit[] {
	if (!text.includes("userMessage") && !text.includes('"message"')) return [];
	const sf = ts.createSourceFile(
		fileName,
		text,
		ts.ScriptTarget.Latest,
		true,
		fileName.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
	);
	const hits: FallbackHit[] = [];
	const hit = (n: ts.Node): void => {
		const { line } = sf.getLineAndCharacterOfPosition(n.getStart(sf));
		hits.push({ file: fileName, line: line + 1 });
	};
	const visit = (n: ts.Node): void => {
		if (
			ts.isBinaryExpression(n) &&
			(n.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken ||
				n.operatorToken.kind === ts.SyntaxKind.BarBarToken) &&
			hasUserMessageOperand(n.left) &&
			isLiteralText(n.right)
		) {
			hit(n);
		} else if (ts.isConditionalExpression(n)) {
			const test = messageKindTest(n.condition);
			if (test && isLiteralText(test.negated ? n.whenTrue : n.whenFalse)) {
				hit(n);
			}
		}
		ts.forEachChild(n, visit);
	};
	visit(sf);
	return hits;
}

export function scanFallbackDir(dir: string): FallbackHit[] {
	const hits: FallbackHit[] = [];
	for (const file of listSources(dir)) {
		hits.push(
			...scanFallbacks(relative(dir, file), readFileSync(file, "utf8")),
		);
	}
	return hits;
}

function pathAliases(root: string): [string, string][] {
	const cfg = join(root, "tsconfig.json");
	if (!existsSync(cfg)) return [];
	const parsed = ts.readConfigFile(cfg, ts.sys.readFile);
	const paths = (
		parsed.config as {
			compilerOptions?: { paths?: Record<string, string[]> };
		}
	)?.compilerOptions?.paths;
	const out: [string, string][] = [];
	for (const [pattern, targets] of Object.entries(paths ?? {})) {
		const target = targets[0];
		if (pattern.endsWith("/*") && target?.endsWith("/*")) {
			out.push([pattern.slice(0, -1), resolvePath(root, target.slice(0, -1))]);
		}
	}
	return out;
}

export function makeConstResolver(root: string): ConstResolver {
	const base = resolvePath(root);
	const aliases = pathAliases(base);
	const cache = new Map<string, ReadonlySet<string> | undefined>();
	return (spec, fromFile) => {
		let target: string | undefined;
		if (spec.startsWith(".")) {
			target = resolvePath(dirname(join(base, fromFile)), spec);
		} else {
			const alias = aliases.find(([prefix]) => spec.startsWith(prefix));
			if (alias) target = join(alias[1], spec.slice(alias[0].length));
		}
		if (!target) return undefined;
		const rel = relative(base, target);
		if (rel.startsWith("..") || rel === "") return undefined;
		const file = [
			target,
			`${target}.ts`,
			`${target}.tsx`,
			join(target, "index.ts"),
			join(target, "index.tsx"),
		].find((f) => existsSync(f) && statSync(f).isFile());
		if (!file) return undefined;
		if (!cache.has(file)) {
			cache.set(file, exportedHanConsts(file, readFileSync(file, "utf8")));
		}
		return cache.get(file);
	};
}

export function scanDir(dir: string, manifest: readonly ManifestEnum[]): Hit[] {
	const hits: Hit[] = [];
	const consts = makeConstResolver(dir);
	for (const file of listSources(dir)) {
		hits.push(
			...scanSource(
				relative(dir, file),
				readFileSync(file, "utf8"),
				manifest,
				consts,
			),
		);
	}
	return hits;
}

export interface Report {
	enums: Record<string, string[]>;
}

export function buildReport(hits: readonly Hit[]): Report {
	const enums: Record<string, string[]> = {};
	for (const h of hits) {
		if (!REPORT_FORMS.has(h.form)) continue;
		const list = enums[h.enumName] ?? [];
		list.push(`${h.file}:${h.line}`);
		enums[h.enumName] = list;
	}
	for (const list of Object.values(enums)) list.sort();
	return {
		enums: Object.fromEntries(
			Object.entries(enums).sort(([a], [b]) => a.localeCompare(b)),
		),
	};
}

export function forbidden(
	hits: readonly Hit[],
	manifest: readonly ManifestEnum[],
): Hit[] {
	const blocked = new Set(
		manifest.filter((e) => e.inCatalog || e.serverOwned).map((e) => e.name),
	);
	return hits.filter((h) => blocked.has(h.enumName));
}

export function main(argv: readonly string[]): number {
	const args = [...argv];
	let reportPath: string | undefined;
	const i = args.indexOf("--report");
	if (i >= 0) {
		reportPath = args[i + 1];
		args.splice(i, 2);
	}
	if (args.length === 0 || (i >= 0 && !reportPath)) {
		console.error("用法：check-enum-text [--report <file>] <dir>...");
		return 2;
	}
	const manifest = loadManifest();
	const hits: Hit[] = [];
	const fallbacks: FallbackHit[] = [];
	for (const dir of args) {
		hits.push(...scanDir(dir, manifest));
		fallbacks.push(...scanFallbackDir(dir));
	}
	if (reportPath) {
		writeFileSync(
			reportPath,
			`${JSON.stringify(buildReport(hits), null, 2)}\n`,
		);
	}
	const bad = forbidden(hits, manifest);
	for (const h of bad) {
		console.error(
			`${h.file}:${h.line}: ${h.rule}/${h.form} ${h.enumName}.${h.member} 成立時產生使用者面文字；這個 enum 的文字在共用目錄（@hawkr/ui-text）或由伺服器擁有`,
		);
	}
	for (const h of fallbacks) {
		console.error(
			`${h.file}:${h.line}: R3 userMessage(…) 後面接了寫死的後備句；改用 @hawkr/api/connect/errors 的 errorText`,
		);
	}
	if (bad.length > 0) {
		console.error(
			`\ncheck-enum-text：${bad.length} 處。文字改用 @hawkr/ui-text 的建構函式，或讀伺服器給的 LocalizedMessage；文字不是這個值的說法時，改成依契約的欄位或伺服器給的可用性分流。`,
		);
	}
	if (bad.length > 0 || fallbacks.length > 0) return 1;
	return 0;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
	try {
		process.exit(main(process.argv.slice(2)));
	} catch (error) {
		console.error(error);
		process.exit(2);
	}
}
