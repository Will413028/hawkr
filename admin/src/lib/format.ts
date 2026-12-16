export function formatAmount(raw: string | undefined | null): string {
	const n = Number(raw);
	if (!Number.isFinite(n)) return raw || "—";
	return `NT$ ${n.toLocaleString()}`;
}

const TAIPEI_UTC_OFFSET_MS = 8 * 60 * 60 * 1000;

export type DateLike = string | number | Date | null | undefined;

const SECONDS_TO_MS_THRESHOLD = 1e12;

function taipeiParts(raw: DateLike): {
	y: number;
	mo: string;
	d: string;
	h: string;
	mi: string;
	s: string;
} | null {
	if (raw === null || raw === undefined || raw === "") return null;
	let ms: number;
	if (raw instanceof Date) ms = raw.getTime();
	else if (typeof raw === "number") {
		ms = raw < SECONDS_TO_MS_THRESHOLD ? raw * 1000 : raw;
	} else {
		const n = Number(raw);
		ms =
			Number.isFinite(n) && raw.trim() !== "" && /^\d+$/.test(raw.trim())
				? n < SECONDS_TO_MS_THRESHOLD
					? n * 1000
					: n
				: new Date(raw).getTime();
	}
	if (!Number.isFinite(ms)) return null;
	const t = new Date(ms + TAIPEI_UTC_OFFSET_MS);
	if (Number.isNaN(t.getTime())) return null;
	const p = (n: number) => String(n).padStart(2, "0");
	return {
		y: t.getUTCFullYear(),
		mo: p(t.getUTCMonth() + 1),
		d: p(t.getUTCDate()),
		h: p(t.getUTCHours()),
		mi: p(t.getUTCMinutes()),
		s: p(t.getUTCSeconds()),
	};
}

export function formatDateTime(iso: DateLike): string {
	const t = taipeiParts(iso);
	if (!t) return typeof iso === "string" && iso ? iso : "—";
	return `${t.y}/${t.mo}/${t.d} ${t.h}:${t.mi}:${t.s}`;
}

export function formatDateTimeShort(iso: DateLike): string {
	const t = taipeiParts(iso);
	if (!t) return typeof iso === "string" && iso ? iso : "—";
	return `${t.y}/${t.mo}/${t.d} ${t.h}:${t.mi}`;
}

export function formatDate(raw: DateLike): string {
	const t = taipeiParts(raw);
	if (!t) return typeof raw === "string" && raw ? raw : "—";
	return `${t.y}/${t.mo}/${t.d}`;
}

export function formatIsoDate(raw: DateLike): string {
	const t = taipeiParts(raw);
	if (!t) return typeof raw === "string" && raw ? raw : "—";
	return `${t.y}-${t.mo}-${t.d}`;
}

export function formatDateLabel(raw: DateLike): string {
	const t = taipeiParts(raw);
	if (!t) return "—";
	return `${t.y}年${Number(t.mo)}月${Number(t.d)}日`;
}

export function formatWeekday(raw: DateLike): string {
	const t = taipeiParts(raw);
	if (!t) return "—";
	const dow = new Date(
		Date.UTC(t.y, Number(t.mo) - 1, Number(t.d)),
	).getUTCDay();
	return `星期${["日", "一", "二", "三", "四", "五", "六"][dow]}`;
}

export function formatTaipeiDateTime(iso: string | undefined | null): string {
	const s = formatDateTime(iso);
	return s === "—" ? s : `${s} (台北)`;
}

export function formatStat(
	value: number | undefined,
	isLoading: boolean,
	isError: boolean,
): string {
	if (isError) return "-- ⚠";
	if (isLoading || value === undefined) return "--";
	return String(value);
}
