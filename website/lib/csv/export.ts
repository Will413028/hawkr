const PLAIN_NUMBER = /^-?\d+(\.\d+)?$/;
const FORMULA_START = /^[=+\-@\t\r]/;

function asText(cell: string): string {
	return FORMULA_START.test(cell) && !PLAIN_NUMBER.test(cell)
		? `'${cell}`
		: cell;
}

export function buildCsvContent(rows: string[][]): string {
	return rows
		.map((row) =>
			row
				.map((cell) => `"${asText(String(cell)).replace(/"/g, '""')}"`)
				.join(","),
		)
		.join("\n");
}

export function downloadCsv(filename: string, rows: string[][]): void {
	const csv = buildCsvContent(rows);
	const blob = new Blob([`﻿${csv}`], { type: "text/csv;charset=utf-8" });
	const url = URL.createObjectURL(blob);
	const a = document.createElement("a");
	a.href = url;
	a.download = filename;
	document.body.appendChild(a);
	a.click();
	document.body.removeChild(a);
	URL.revokeObjectURL(url);
}
