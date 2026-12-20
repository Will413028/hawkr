import {
	type ShippingProfile,
	type ShippingRate,
	ShippingRateKind,
	type ShippingZone,
	type ShippingZoneMember,
	type ShippingZoneTemplate,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { countyByCode, townByCode } from "@hawkr/twaddr/lookup";
import {
	minorToWholeMoney,
	minorUnits,
	minorUnitsOrUndefined,
} from "@/lib/money/minor-units";

export const SHIPPING_REGIONS: readonly string[] = ["TW"];
export const TAIWAN = "TW";
export const MAX_HANDLING_DAYS = 7;
export const MAX_NAME_RUNES = 50;

export interface MemberDraft {
	regionCode: string;
	administrativeArea: string;
	locality: string;
}

export interface RateDraft {
	optionId: string;
	kind: ShippingRateKind;
	amount: string;
	additionalItemAmount: string;
	threshold: string;
	transitDaysMin: string;
	transitDaysMax: string;
}

export interface ZoneDraft {
	key: string;
	name: string;
	isRestOfWorld: boolean;
	members: MemberDraft[];
	rates: RateDraft[];
}

export interface ProfileDraft {
	profileId: string;
	etag: string;
	name: string;
	isDefault: boolean;
	handlingDays: string;
	zones: ZoneDraft[];
}

let seq = 0;

export function nextZoneKey(): string {
	seq += 1;
	return `zone-${seq}`;
}

export function blankRate(
	optionId: string,
	overrides: Partial<RateDraft> = {},
): RateDraft {
	return {
		optionId,
		kind: ShippingRateKind.FLAT,
		amount: "",
		additionalItemAmount: "",
		threshold: "",
		transitDaysMin: "1",
		transitDaysMax: "3",
		...overrides,
	};
}

export function blankZone(overrides: Partial<ZoneDraft> = {}): ZoneDraft {
	return {
		key: nextZoneKey(),
		name: "",
		isRestOfWorld: false,
		members: [],
		rates: [],
		...overrides,
	};
}

export function blankProfile(
	name: string,
	zoneName: string,
	isDefault: boolean,
	optionId: string,
): ProfileDraft {
	return {
		profileId: "",
		etag: "",
		name,
		isDefault,
		handlingDays: "3",
		zones: [
			blankZone({
				name: zoneName,
				members: [memberOf(TAIWAN, "", "")],
				rates: [blankRate(optionId)],
			}),
		],
	};
}

export function memberOf(
	regionCode: string,
	administrativeArea: string,
	locality: string,
): MemberDraft {
	return { regionCode, administrativeArea, locality };
}

export function memberKey(member: MemberDraft): string {
	return `${member.regionCode}|${member.administrativeArea}|${member.locality}`;
}

export function membersOverlap(a: MemberDraft, b: MemberDraft): boolean {
	if (a.regionCode !== b.regionCode) return false;
	if (
		a.administrativeArea !== "" &&
		b.administrativeArea !== "" &&
		a.administrativeArea !== b.administrativeArea
	)
		return false;
	if (a.locality !== "" && b.locality !== "" && a.locality !== b.locality)
		return false;
	return true;
}

export function overlapsAny(
	member: MemberDraft,
	existing: readonly MemberDraft[],
): boolean {
	return existing.some((m) => membersOverlap(m, member));
}

export function membersConflict(
	members: readonly MemberDraft[],
	others: readonly MemberDraft[],
): boolean {
	return members.some(
		(member, index) =>
			overlapsAny(member, others) ||
			overlapsAny(member, members.slice(index + 1)),
	);
}

export function withLatestEtag(
	draft: ProfileDraft,
	latest: { etag: string },
): ProfileDraft {
	return { ...draft, etag: latest.etag };
}

export function memberLabel(
	member: MemberDraft,
	regionName: (code: string) => string,
): string {
	if (member.regionCode === TAIWAN) {
		const town = member.locality ? townByCode(member.locality) : undefined;
		if (town) return `${town.countyName}${town.name}`;
		const county = member.administrativeArea
			? countyByCode(member.administrativeArea)
			: undefined;
		if (county) return county.name;
	}
	return regionName(member.regionCode);
}

function memberFromProto(member: ShippingZoneMember): MemberDraft {
	return memberOf(
		member.regionCode,
		member.administrativeArea,
		member.locality,
	);
}

export function zoneFromTemplate(
	template: ShippingZoneTemplate,
	name: string,
	optionId: string,
): ZoneDraft {
	return blankZone({
		name,
		members: template.members.map(memberFromProto),
		rates: [blankRate(optionId)],
	});
}

function rateFromProto(rate: ShippingRate): RateDraft {
	const additional = minorUnitsOrUndefined(rate.additionalItemAmount);
	const threshold = minorUnitsOrUndefined(rate.freeShippingThreshold);
	return {
		optionId: rate.optionId,
		kind: rate.kind,
		amount: rate.amount === undefined ? "" : minorUnits(rate.amount).toString(),
		additionalItemAmount: additional === undefined ? "" : additional.toString(),
		threshold: threshold === undefined ? "" : threshold.toString(),
		transitDaysMin: String(rate.transitDaysMin),
		transitDaysMax: String(rate.transitDaysMax),
	};
}

function zoneFromProto(zone: ShippingZone): ZoneDraft {
	return {
		key: nextZoneKey(),
		name: zone.name,
		isRestOfWorld: zone.isRestOfWorld,
		members: zone.members.map(memberFromProto),
		rates: zone.rates.map(rateFromProto),
	};
}

export function draftFromProfile(profile: ShippingProfile): ProfileDraft {
	return {
		profileId: profile.profileId,
		etag: profile.etag,
		name: profile.name,
		isDefault: profile.isDefault,
		handlingDays: String(profile.handlingDays),
		zones: profile.zones.map(zoneFromProto),
	};
}

const DIGITS = /^\d+$/;
const POSITIVE = /^[1-9]\d*$/;

export type ZoneField = "name" | "members" | "rates";

export type RateField =
	| "amount"
	| "additionalItemAmount"
	| "threshold"
	| "transitDays";

export function chargesAdditionalItems(rate: {
	kind: ShippingRateKind;
}): boolean {
	return rate.kind === ShippingRateKind.PER_ITEM;
}

export function rateProblems(rate: RateDraft): RateField[] {
	const out: RateField[] = [];
	if (!DIGITS.test(rate.amount)) out.push("amount");
	if (
		rate.kind === ShippingRateKind.PER_ITEM &&
		!DIGITS.test(rate.additionalItemAmount)
	)
		out.push("additionalItemAmount");
	if (
		rate.threshold !== "" &&
		(!POSITIVE.test(rate.threshold) || Number(rate.amount) === 0)
	)
		out.push("threshold");
	const min = Number(rate.transitDaysMin);
	const max = Number(rate.transitDaysMax);
	if (
		!POSITIVE.test(rate.transitDaysMin) ||
		!POSITIVE.test(rate.transitDaysMax) ||
		max < min ||
		max > 90
	)
		out.push("transitDays");
	return out;
}

export function zoneProblems(zone: ZoneDraft): ZoneField[] {
	const out: ZoneField[] = [];
	if (zone.name.trim() === "" || [...zone.name.trim()].length > MAX_NAME_RUNES)
		out.push("name");
	if (!zone.isRestOfWorld && zone.members.length === 0) out.push("members");
	if (
		zone.rates.length === 0 ||
		zone.rates.some((r) => rateProblems(r).length > 0)
	)
		out.push("rates");
	return out;
}

export function handlingDaysProblem(value: string): boolean {
	const days = Number(value);
	return !DIGITS.test(value) || days < 1 || days > MAX_HANDLING_DAYS;
}

export function profileProblem(draft: ProfileDraft): boolean {
	return (
		draft.name.trim() === "" ||
		[...draft.name.trim()].length > MAX_NAME_RUNES ||
		handlingDaysProblem(draft.handlingDays) ||
		draft.zones.length === 0 ||
		draft.zones.some((z) => zoneProblems(z).length > 0)
	);
}

export function rateText(
	rate: RateDraft,
	currency: string,
	labels: {
		perItem: (values: { first: string; more: string }) => string;
		flat: (values: { amount: string }) => string;
		freeAbove: (values: { amount: string }) => string;
	},
): string {
	const money = (value: string) =>
		formatMoney(minorToWholeMoney(currency, BigInt(value || "0")));
	const base = chargesAdditionalItems(rate)
		? labels.perItem({
				first: money(rate.amount),
				more: money(rate.additionalItemAmount),
			})
		: labels.flat({ amount: money(rate.amount) });
	const free =
		rate.threshold === ""
			? ""
			: ` · ${labels.freeAbove({ amount: money(rate.threshold) })}`;
	return `${base}${free}`;
}

export function toProfileInput(draft: ProfileDraft, currency: string) {
	const money = (value: string) => minorToWholeMoney(currency, BigInt(value));
	return {
		...(draft.profileId === "" ? {} : { profileId: draft.profileId }),
		name: draft.name.trim(),
		isDefault: draft.isDefault,
		etag: draft.etag,
		handlingDays: Number(draft.handlingDays),
		zones: draft.zones.map((zone) => ({
			name: zone.name.trim(),
			isRestOfWorld: zone.isRestOfWorld,
			members: zone.isRestOfWorld
				? []
				: zone.members.map((m) => ({
						regionCode: m.regionCode,
						administrativeArea: m.administrativeArea,
						locality: m.locality,
					})),
			rates: zone.rates.map((rate) => ({
				optionId: rate.optionId,
				kind: rate.kind,
				amount: money(rate.amount),
				...(rate.kind === ShippingRateKind.PER_ITEM
					? { additionalItemAmount: money(rate.additionalItemAmount) }
					: {}),
				...(rate.threshold === ""
					? {}
					: { freeShippingThreshold: money(rate.threshold) }),
				transitDaysMin: Number(rate.transitDaysMin),
				transitDaysMax: Number(rate.transitDaysMax),
			})),
		})),
	};
}

const ZONE_PATH = /^profile\.zones\[(\d+)\]\.(.+)$/;
const RATE_PATH = /^rates\[(\d+)\]\.(.+)$/;

const SERVER_FIELD: Record<string, ZoneField> = {
	name: "name",
	members: "members",
	rates: "rates",
};

const SERVER_RATE_FIELD: Record<string, RateField> = {
	amount: "amount",
	additional_item_amount: "additionalItemAmount",
	free_shipping_threshold: "threshold",
	transit_days_min: "transitDays",
	transit_days_max: "transitDays",
};

export function zoneServerErrors(
	fields: Record<string, string>,
	index: number,
): Partial<Record<ZoneField, string>> {
	const out: Partial<Record<ZoneField, string>> = {};
	for (const [path, message] of Object.entries(fields)) {
		const match = ZONE_PATH.exec(path);
		if (!match || Number(match[1]) !== index) continue;
		const rest = match[2] ?? "";
		const rate = RATE_PATH.exec(rest);
		const field = rate ? "rates" : SERVER_FIELD[rest.replace(/\[\d+\]/g, "")];
		if (field !== undefined && out[field] === undefined) out[field] = message;
	}
	return out;
}

export function rateServerErrors(
	fields: Record<string, string>,
	zoneIndex: number,
	rateIndex: number,
): Partial<Record<RateField, string>> {
	const out: Partial<Record<RateField, string>> = {};
	for (const [path, message] of Object.entries(fields)) {
		const zone = ZONE_PATH.exec(path);
		if (!zone || Number(zone[1]) !== zoneIndex) continue;
		const rate = RATE_PATH.exec(zone[2] ?? "");
		if (!rate || Number(rate[1]) !== rateIndex) continue;
		const field = SERVER_RATE_FIELD[rate[2] ?? ""];
		if (field !== undefined && out[field] === undefined) out[field] = message;
	}
	return out;
}

export function profileServerErrors(fields: Record<string, string>): {
	name?: string;
	isDefault?: string;
	handlingDays?: string;
	zones?: string;
} {
	return {
		name: fields["profile.name"],
		isDefault: fields["profile.is_default"],
		handlingDays: fields["profile.handling_days"],
		zones: fields["profile.zones"],
	};
}

export interface OptionZoneRef {
	profileId: string;
	profileName: string;
	zoneName: string;
}

export function optionZoneUsage(
	profiles: readonly ShippingProfile[],
	optionId: string,
): { using: OptionZoneRef[]; emptied: OptionZoneRef[] } {
	const using: OptionZoneRef[] = [];
	const emptied: OptionZoneRef[] = [];
	for (const profile of profiles) {
		for (const zone of profile.zones) {
			if (!zone.rates.some((r) => r.optionId === optionId)) continue;
			const ref = {
				profileId: profile.profileId,
				profileName: profile.name,
				zoneName: zone.name,
			};
			using.push(ref);
			if (zone.rates.every((r) => r.optionId === optionId)) emptied.push(ref);
		}
	}
	return { using, emptied };
}

export function reloadByOptionId<T extends { optionId: string }>(
	fresh: readonly T[],
	optionId: string,
): T | undefined {
	return fresh.find((o) => o.optionId === optionId);
}
