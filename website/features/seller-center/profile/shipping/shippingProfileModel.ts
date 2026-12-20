import {
	type ShippingProfile,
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

export interface ZoneDraft {
	key: string;
	name: string;
	isRestOfWorld: boolean;
	members: MemberDraft[];
	kind: ShippingRateKind;
	amount: string;
	additionalItemAmount: string;
	threshold: string;
	handlingDays: string;
	transitDaysMin: string;
	transitDaysMax: string;
}

export interface ProfileDraft {
	profileId: string;
	etag: string;
	name: string;
	isDefault: boolean;
	zones: ZoneDraft[];
}

let seq = 0;

export function nextZoneKey(): string {
	seq += 1;
	return `zone-${seq}`;
}

export function blankZone(overrides: Partial<ZoneDraft> = {}): ZoneDraft {
	return {
		key: nextZoneKey(),
		name: "",
		isRestOfWorld: false,
		members: [],
		kind: ShippingRateKind.FLAT,
		amount: "",
		additionalItemAmount: "",
		threshold: "",
		handlingDays: "3",
		transitDaysMin: "1",
		transitDaysMax: "3",
		...overrides,
	};
}

export function blankProfile(
	name: string,
	zoneName: string,
	isDefault: boolean,
): ProfileDraft {
	return {
		profileId: "",
		etag: "",
		name,
		isDefault,
		zones: [
			blankZone({
				name: zoneName,
				members: [memberOf(TAIWAN, "", "")],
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
): ZoneDraft {
	return blankZone({ name, members: template.members.map(memberFromProto) });
}

function amountText(money: ShippingZone["rate"]) {
	return money?.amount === undefined ? "" : minorUnits(money.amount).toString();
}

function zoneFromProto(zone: ShippingZone): ZoneDraft {
	const rate = zone.rate;
	const additional = minorUnitsOrUndefined(rate?.additionalItemAmount);
	const threshold = minorUnitsOrUndefined(rate?.freeShippingThreshold);
	return {
		key: nextZoneKey(),
		name: zone.name,
		isRestOfWorld: zone.isRestOfWorld,
		members: zone.members.map(memberFromProto),
		kind: rate?.kind ?? ShippingRateKind.FLAT,
		amount: amountText(rate),
		additionalItemAmount: additional === undefined ? "" : additional.toString(),
		threshold: threshold === undefined ? "" : threshold.toString(),
		handlingDays: String(zone.handlingDays),
		transitDaysMin: String(zone.transitDaysMin),
		transitDaysMax: String(zone.transitDaysMax),
	};
}

export function draftFromProfile(profile: ShippingProfile): ProfileDraft {
	return {
		profileId: profile.profileId,
		etag: profile.etag,
		name: profile.name,
		isDefault: profile.isDefault,
		zones: profile.zones.map(zoneFromProto),
	};
}

const DIGITS = /^\d+$/;
const POSITIVE = /^[1-9]\d*$/;

export type ZoneField =
	| "name"
	| "members"
	| "amount"
	| "additionalItemAmount"
	| "threshold"
	| "handlingDays"
	| "transitDays";

export function chargesAdditionalItems(zone: {
	kind: ShippingRateKind;
}): boolean {
	return zone.kind === ShippingRateKind.PER_ITEM;
}

export function zoneProblems(zone: ZoneDraft): ZoneField[] {
	const out: ZoneField[] = [];
	if (zone.name.trim() === "" || [...zone.name.trim()].length > MAX_NAME_RUNES)
		out.push("name");
	if (!zone.isRestOfWorld && zone.members.length === 0) out.push("members");
	if (!DIGITS.test(zone.amount)) out.push("amount");
	if (
		zone.kind === ShippingRateKind.PER_ITEM &&
		!DIGITS.test(zone.additionalItemAmount)
	)
		out.push("additionalItemAmount");
	if (
		zone.threshold !== "" &&
		(!POSITIVE.test(zone.threshold) || Number(zone.amount) === 0)
	)
		out.push("threshold");
	const days = Number(zone.handlingDays);
	if (!DIGITS.test(zone.handlingDays) || days < 1 || days > MAX_HANDLING_DAYS)
		out.push("handlingDays");
	const min = Number(zone.transitDaysMin);
	const max = Number(zone.transitDaysMax);
	if (
		!POSITIVE.test(zone.transitDaysMin) ||
		!POSITIVE.test(zone.transitDaysMax) ||
		max < min ||
		max > 90
	)
		out.push("transitDays");
	return out;
}

export function profileProblem(draft: ProfileDraft): boolean {
	return (
		draft.name.trim() === "" ||
		[...draft.name.trim()].length > MAX_NAME_RUNES ||
		draft.zones.length === 0 ||
		draft.zones.some((z) => zoneProblems(z).length > 0)
	);
}

export function zoneRateText(
	zone: ZoneDraft,
	currency: string,
	labels: {
		perItem: (values: { first: string; more: string }) => string;
		flat: (values: { amount: string }) => string;
		freeAbove: (values: { amount: string }) => string;
	},
): string {
	const money = (value: string) =>
		formatMoney(minorToWholeMoney(currency, BigInt(value || "0")));
	const base = chargesAdditionalItems(zone)
		? labels.perItem({
				first: money(zone.amount),
				more: money(zone.additionalItemAmount),
			})
		: labels.flat({ amount: money(zone.amount) });
	const free =
		zone.threshold === ""
			? ""
			: ` · ${labels.freeAbove({ amount: money(zone.threshold) })}`;
	return `${base}${free}`;
}

export function toProfileInput(draft: ProfileDraft, currency: string) {
	const money = (value: string) => minorToWholeMoney(currency, BigInt(value));
	return {
		...(draft.profileId === "" ? {} : { profileId: draft.profileId }),
		name: draft.name.trim(),
		isDefault: draft.isDefault,
		etag: draft.etag,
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
			handlingDays: Number(zone.handlingDays),
			transitDaysMin: Number(zone.transitDaysMin),
			transitDaysMax: Number(zone.transitDaysMax),
			rate: {
				kind: zone.kind,
				amount: money(zone.amount),
				...(zone.kind === ShippingRateKind.PER_ITEM
					? { additionalItemAmount: money(zone.additionalItemAmount) }
					: {}),
				...(zone.threshold === ""
					? {}
					: { freeShippingThreshold: money(zone.threshold) }),
			},
		})),
	};
}

const ZONE_PATH = /^profile\.zones\[(\d+)\]\.(.+)$/;

const SERVER_FIELD: Record<string, ZoneField> = {
	name: "name",
	members: "members",
	"rate.amount": "amount",
	"rate.additional_item_amount": "additionalItemAmount",
	"rate.free_shipping_threshold": "threshold",
	handling_days: "handlingDays",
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
		const rest = (match[2] ?? "").replace(/\[\d+\]/g, "");
		const field = SERVER_FIELD[rest];
		if (field !== undefined && out[field] === undefined) out[field] = message;
	}
	return out;
}

export function profileServerErrors(fields: Record<string, string>): {
	name?: string;
	isDefault?: string;
	zones?: string;
} {
	return {
		name: fields["profile.name"],
		isDefault: fields["profile.is_default"],
		zones: fields["profile.zones"],
	};
}

export function firstItemAmountText(zone: ShippingZone): string {
	return zone.rate?.amount === undefined ? "" : formatMoney(zone.rate.amount);
}
