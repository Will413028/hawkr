export const TAIPEI_UTC_OFFSET_MS = 8 * 60 * 60 * 1000;

const SECONDS_TO_MS_THRESHOLD = 1e12;

export type DateLike = string | number | Date | null | undefined;

const WALL_CLOCK_RE =
	/^(\d{4})[/-](\d{1,2})[/-](\d{1,2})(?:[T ](\d{1,2}):(\d{2})(?::(\d{2})(?:\.(\d{1,3})\d*)?)?)?$/;

export function toEpochMs(raw: DateLike): number | null {
	if (raw === null || raw === undefined || raw === "") return null;

	if (raw instanceof Date) {
		const ms = raw.getTime();
		return Number.isFinite(ms) && ms !== 0 ? ms : null;
	}

	if (typeof raw === "number") {
		if (!Number.isFinite(raw) || raw === 0) return null;
		return Math.abs(raw) < SECONDS_TO_MS_THRESHOLD ? raw * 1000 : raw;
	}

	const text = raw.trim();

	if (/^-?\d+$/.test(text)) return toEpochMs(Number(text));

	const wall = WALL_CLOCK_RE.exec(text);
	if (wall) {
		const year = Number(wall[1]);
		const month = Number(wall[2]);
		const day = Number(wall[3]);
		const hour = Number(wall[4] ?? 0);
		const minute = Number(wall[5] ?? 0);
		const second = Number(wall[6] ?? 0);
		if (hour > 23 || minute > 59 || second > 59) return null;
		const utcMs =
			Date.UTC(
				year,
				month - 1,
				day,
				hour,
				minute,
				second,
				Number((wall[7] ?? "").padEnd(3, "0") || 0),
			) - TAIPEI_UTC_OFFSET_MS;
		if (!Number.isFinite(utcMs) || utcMs === 0) return null;
		const back = new Date(utcMs + TAIPEI_UTC_OFFSET_MS);
		if (
			back.getUTCFullYear() !== year ||
			back.getUTCMonth() + 1 !== month ||
			back.getUTCDate() !== day
		) {
			return null;
		}
		return utcMs;
	}

	const parsed = Date.parse(text);
	return Number.isFinite(parsed) && parsed !== 0 ? parsed : null;
}

const pad = (n: number) => String(n).padStart(2, "0");

export interface TaipeiParts {
	year: number;

	month: number;
	day: number;
	hour: number;
	minute: number;

	weekday: number;
}

function partsFromMs(ms: number): TaipeiParts {
	const t = new Date(ms + TAIPEI_UTC_OFFSET_MS);
	return {
		year: t.getUTCFullYear(),
		month: t.getUTCMonth() + 1,
		day: t.getUTCDate(),
		hour: t.getUTCHours(),
		minute: t.getUTCMinutes(),
		weekday: t.getUTCDay(),
	};
}

export function taipeiParts(raw: DateLike): TaipeiParts | null {
	const ms = toEpochMs(raw);
	return ms === null ? null : partsFromMs(ms);
}

export function formatTaipeiDate(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { year, month, day } = partsFromMs(ms);
	return `${year}/${pad(month)}/${pad(day)}`;
}

export function formatTaipeiIsoDate(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { year, month, day } = partsFromMs(ms);
	return `${year}-${pad(month)}-${pad(day)}`;
}

export function formatTaipeiDateTime(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { year, month, day, hour, minute } = partsFromMs(ms);
	return `${year}/${pad(month)}/${pad(day)} ${pad(hour)}:${pad(minute)}`;
}

export function formatTaipeiMonthDayTime(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { month, day, hour, minute } = partsFromMs(ms);
	return `${pad(month)}/${pad(day)} ${pad(hour)}:${pad(minute)}`;
}

export function formatTaipeiMonthDay(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { month, day } = partsFromMs(ms);
	return `${month}月${day}日`;
}

export function formatTaipeiShortDate(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { month, day } = partsFromMs(ms);
	return `${month}/${day}`;
}

export function formatTaipeiTime(raw: DateLike): string {
	const ms = toEpochMs(raw);
	if (ms === null) return "";

	const { hour, minute } = partsFromMs(ms);
	return `${pad(hour)}:${pad(minute)}`;
}

const DAY_MS = 24 * 60 * 60 * 1000;

function isoSecondsUtc(ms: number): string {
	const t = new Date(ms);
	return (
		`${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}` +
		`T${pad(t.getUTCHours())}:${pad(t.getUTCMinutes())}:${pad(t.getUTCSeconds())}Z`
	);
}

export function taipeiDayStartUtc(day: string): string {
	const ms = toEpochMs(day);
	return ms === null ? "" : isoSecondsUtc(ms);
}

export function taipeiDayEndUtc(day: string): string {
	const ms = toEpochMs(day);
	return ms === null ? "" : isoSecondsUtc(ms + DAY_MS - 1000);
}
