import {
	type Timestamp,
	timestampFromMs,
	timestampMs,
} from "@bufbuild/protobuf/wkt";

const TAIPEI_OFFSET_MS = 8 * 60 * 60 * 1000;
const DAY_MS = 24 * 60 * 60 * 1000;

export interface BannerSchedule {
	startTime?: Timestamp;
	endTime?: Timestamp;
}

export interface BannerScheduleForm {
	startDate: string;
	endDate: string;
	noExpiry: boolean;
}

function taipeiDate(ms: number): string {
	return new Date(ms + TAIPEI_OFFSET_MS).toISOString().slice(0, 10);
}

function taipeiMidnight(date: string): number {
	return Date.parse(`${date}T00:00:00+08:00`);
}

export function startDateOf(ts: Timestamp | undefined): string {
	return ts ? taipeiDate(timestampMs(ts)) : "";
}

export function endDateOf(ts: Timestamp | undefined): string {
	return ts ? taipeiDate(timestampMs(ts) - 1) : "";
}

export function scheduleFromBanner(b: BannerSchedule): BannerScheduleForm {
	return {
		startDate: startDateOf(b.startTime),
		endDate: endDateOf(b.endTime),
		noExpiry: !b.endTime,
	};
}

export function scheduleToBanner(form: BannerScheduleForm): BannerSchedule {
	return {
		startTime: form.startDate
			? timestampFromMs(taipeiMidnight(form.startDate))
			: undefined,
		endTime:
			form.noExpiry || !form.endDate
				? undefined
				: timestampFromMs(taipeiMidnight(form.endDate) + DAY_MS),
	};
}
