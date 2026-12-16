const ISO_DATE = /^(\d{4})-(\d{2})-(\d{2})$/;

export type CalendarDate = { year: number; month: number; day: number };

export function parseDate(value: string): CalendarDate | undefined {
	const match = ISO_DATE.exec(value);
	if (!match) return undefined;
	const year = Number(match[1]);
	if (year < 1) return undefined;
	const month = Number(match[2]);
	const day = Number(match[3]);
	const check = new Date(0);
	check.setUTCFullYear(year, month - 1, day);
	if (
		check.getUTCFullYear() !== year ||
		check.getUTCMonth() !== month - 1 ||
		check.getUTCDate() !== day
	) {
		return undefined;
	}
	return { year, month, day };
}

export function formatDate(date: CalendarDate | undefined): string {
	if (!date?.year || !date.month || !date.day) return "";
	const year = String(date.year).padStart(4, "0");
	const month = String(date.month).padStart(2, "0");
	const day = String(date.day).padStart(2, "0");
	return `${year}-${month}-${day}`;
}
