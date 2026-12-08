const WIRE_DATE = /^\d{4}-\d{2}-\d{2}$/u;

export function isWireDate(value: string): boolean {
	return WIRE_DATE.test(value);
}

export interface DateRangeCheck {
	ok: boolean;

	message: string;
}

export function checkDateRange(from: string, to: string): DateRangeCheck {
	for (const [value, name] of [
		[from, "起始日期"],
		[to, "結束日期"],
	] as const) {
		if (value !== "" && !isWireDate(value)) {
			return { ok: false, message: `${name}格式不正確，請使用 YYYY-MM-DD。` };
		}
	}
	if (from !== "" && to !== "" && from > to) {
		return {
			ok: false,
			message: "起始日期不能晚於結束日期，這樣的區間查不到任何資料。",
		};
	}
	return { ok: true, message: "" };
}
