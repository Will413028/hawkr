export const TABLE_MAX_COLS = 10;
export const TABLE_MAX_ROWS = 50;
export const TABLE_MAX_CELL_LEN = 200;

const ESCAPE_ENTITIES: Record<string, string> = {
	"&": "&amp;",
	"<": "&lt;",
	">": "&gt;",
	'"': "&quot;",
	"'": "&#39;",
};

function escapeHtml(text: string): string {
	return text.replace(/[&<>]/g, (c) => ESCAPE_ENTITIES[c] ?? c);
}

function escapeAttr(text: string): string {
	return text.replace(/[&<>"']/g, (c) => ESCAPE_ENTITIES[c] ?? c);
}

function unescapeHtml(text: string): string {
	return text
		.replace(/&lt;/g, "<")
		.replace(/&gt;/g, ">")
		.replace(/&quot;/g, '"')
		.replace(/&#39;/g, "'")
		.replace(/&amp;/g, "&");
}

const INLINE_KEEP = new Set([
	"B",
	"STRONG",
	"I",
	"EM",
	"U",
	"A",
	"SPAN",
	"FONT",
]);

function sanitizeInline(node: Node): string {
	if (node.nodeType === Node.TEXT_NODE) {
		return escapeHtml(node.textContent ?? "");
	}
	if (node.nodeType !== Node.ELEMENT_NODE) return "";
	const el = node as HTMLElement;
	const inner = Array.from(el.childNodes).map(sanitizeInline).join("");
	if (!INLINE_KEEP.has(el.tagName)) return inner;
	switch (el.tagName) {
		case "B":
		case "STRONG":
			return inner ? `<b>${inner}</b>` : "";
		case "I":
		case "EM":
			return inner ? `<i>${inner}</i>` : "";
		case "U":
			return inner ? `<u>${inner}</u>` : "";
		case "A": {
			const href = el.getAttribute("href") ?? "";
			return /^https?:\/\//i.test(href) && inner
				? `<a href="${escapeAttr(href)}">${inner}</a>`
				: inner;
		}
		case "SPAN": {
			const color = el.style?.color ?? "";
			return color && inner
				? `<span style="color:${escapeAttr(color)}">${inner}</span>`
				: inner;
		}
		case "FONT": {
			const color = el.getAttribute("color") ?? "";
			return color && inner
				? `<span style="color:${escapeAttr(color)}">${inner}</span>`
				: inner;
		}
		default:
			return inner;
	}
}

export function normalizeGrid(grid: string[][]): string[][] | null {
	const rows = grid.filter((cells) => cells.some((c) => c.trim().length > 0));
	if (rows.length === 0) return null;
	const width = Math.max(...rows.map((r) => r.length));
	return rows.map((r) =>
		r.length < width ? [...r, ...Array(width - r.length).fill("")] : r,
	);
}

export function htmlToGrid(html: string | null | undefined): string[][] | null {
	if (!html || !/<table[\s>]/i.test(html)) return null;
	if (typeof DOMParser === "undefined") return null;
	const doc = new DOMParser().parseFromString(html, "text/html");
	const table = doc.querySelector("table");
	if (!table) return null;
	const rows = Array.from(table.querySelectorAll("tr"));
	const grid = rows
		.map((tr) =>
			Array.from(tr.querySelectorAll("td, th")).map((cell) =>
				sanitizeInline(cell).trim(),
			),
		)
		.filter((cells) => cells.length > 0);
	return normalizeGrid(grid);
}

export function tsvToGrid(plain: string | null | undefined): string[][] | null {
	if (!plain?.includes("\t")) return null;
	const lines = plain
		.replace(/\r\n?/g, "\n")
		.split("\n")
		.filter((l) => l.trim().length > 0);
	if (lines.length < 2) return null;
	if (!lines.every((l) => l.includes("\t"))) return null;
	return lines.map((l) => l.split("\t").map((c) => escapeHtml(c.trim())));
}

export function parseClipboardGrid(
	html: string | null | undefined,
	plain: string | null | undefined,
): string[][] | null {
	return htmlToGrid(html) ?? tsvToGrid(plain);
}

export function clampGrid(grid: string[][]): {
	grid: string[][];
	clamped: boolean;
} {
	let clamped = false;
	if (grid.length > TABLE_MAX_ROWS) clamped = true;
	const rows = grid.slice(0, TABLE_MAX_ROWS).map((row) => {
		if (row.length > TABLE_MAX_COLS) clamped = true;
		return row.slice(0, TABLE_MAX_COLS).map((cell) => {
			const text = unescapeHtml(cell.replace(/<[^>]*>/g, ""));
			if (text.length <= TABLE_MAX_CELL_LEN) return cell;
			clamped = true;
			return escapeHtml(text.slice(0, TABLE_MAX_CELL_LEN));
		});
	});
	return { grid: rows, clamped };
}
