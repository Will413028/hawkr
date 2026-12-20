import { ShippingRateKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import {
	blankProfile,
	blankRate,
	blankZone,
	handlingDaysProblem,
	memberOf,
	membersConflict,
	membersOverlap,
	overlapsAny,
	profileProblem,
	profileServerErrors,
	rateProblems,
	rateServerErrors,
	rateText,
	toProfileInput,
	withLatestEtag,
	zoneProblems,
	zoneServerErrors,
} from "./shippingProfileModel";

function validZone() {
	return blankZone({
		name: "台灣",
		members: [memberOf("TW", "", "")],
		rates: [blankRate("1", { amount: "60" })],
	});
}

function onlyRate(zone: ReturnType<typeof blankZone>) {
	const rate = zone.rates[0];
	if (!rate) throw new Error("rate missing");
	return rate;
}

describe("membersOverlap", () => {
	it("treats a county as covering its towns", () => {
		expect(
			membersOverlap(memberOf("TW", "10016", ""), memberOf("TW", "10016", "1")),
		).toBe(true);
	});
	it("keeps different counties apart", () => {
		expect(
			membersOverlap(memberOf("TW", "10016", ""), memberOf("TW", "09020", "")),
		).toBe(false);
	});
	it("treats a whole country as covering everything inside it", () => {
		expect(
			overlapsAny(memberOf("TW", "10016", ""), [memberOf("TW", "", "")]),
		).toBe(true);
		expect(overlapsAny(memberOf("JP", "", ""), [memberOf("TW", "", "")])).toBe(
			false,
		);
	});
});

describe("rateProblems", () => {
	it("accepts a complete rate", () => {
		expect(rateProblems(onlyRate(validZone()))).toEqual([]);
	});
	it("rejects a threshold when the fee is 0", () => {
		expect(
			rateProblems({ ...onlyRate(validZone()), amount: "0", threshold: "500" }),
		).toContain("threshold");
	});
	it("requires the additional item fee for per-item rates", () => {
		expect(
			rateProblems({
				...onlyRate(validZone()),
				kind: ShippingRateKind.PER_ITEM,
			}),
		).toContain("additionalItemAmount");
	});
	it("requires transit max not below min", () => {
		expect(
			rateProblems({
				...onlyRate(validZone()),
				transitDaysMin: "5",
				transitDaysMax: "2",
			}),
		).toContain("transitDays");
	});
});

describe("zoneProblems", () => {
	it("accepts a complete zone", () => {
		expect(zoneProblems(validZone())).toEqual([]);
	});
	it("requires at least one offered option", () => {
		expect(zoneProblems({ ...validZone(), rates: [] })).toContain("rates");
	});
	it("flags a zone whose offered rate is invalid", () => {
		expect(
			zoneProblems({
				...validZone(),
				rates: [blankRate("1", { amount: "" })],
			}),
		).toContain("rates");
	});
	it("needs destinations unless the zone is the rest of the world", () => {
		expect(zoneProblems({ ...validZone(), members: [] })).toContain("members");
		expect(
			zoneProblems({ ...validZone(), members: [], isRestOfWorld: true }),
		).toEqual([]);
	});
});

describe("handlingDaysProblem", () => {
	it("keeps handling days between 1 and 7", () => {
		expect(handlingDaysProblem("7")).toBe(false);
		expect(handlingDaysProblem("8")).toBe(true);
		expect(handlingDaysProblem("0")).toBe(true);
	});
	it("makes the profile invalid", () => {
		const draft = blankProfile("標準", "台灣", true, "1");
		const rate = draft.zones[0]?.rates[0];
		if (!rate) throw new Error("rate missing");
		rate.amount = "60";
		expect(profileProblem(draft)).toBe(false);
		expect(profileProblem({ ...draft, handlingDays: "8" })).toBe(true);
	});
});

describe("toProfileInput", () => {
	it("sends handling days on the profile and each rate with its option and money in minor units", () => {
		const draft = blankProfile("標準", "台灣", true, "7");
		draft.handlingDays = "2";
		const rateDraft = draft.zones[0]?.rates[0];
		if (!rateDraft) throw new Error("rate missing");
		rateDraft.amount = "60";
		rateDraft.threshold = "1000";
		const input = toProfileInput(draft, "TWD");
		expect(input.name).toBe("標準");
		expect(input.isDefault).toBe(true);
		expect(input.handlingDays).toBe(2);
		expect(input.zones).toHaveLength(1);
		const rate = input.zones[0]?.rates[0];
		expect(rate?.optionId).toBe("7");
		expect(rate?.amount).toMatchObject({
			currencyCode: "TWD",
			units: BigInt(60),
		});
		expect(rate?.freeShippingThreshold).toMatchObject({ units: BigInt(1000) });
		expect(rate?.transitDaysMin).toBe(1);
		expect(rate).not.toHaveProperty("additionalItemAmount");
		expect(profileProblem(draft)).toBe(false);
	});
	it("keeps one rate per offered option with its own threshold", () => {
		const draft = blankProfile("標準", "台灣", true, "1");
		const zone = draft.zones[0];
		if (!zone) throw new Error("zone missing");
		zone.rates = [
			blankRate("1", { amount: "60", threshold: "1000" }),
			blankRate("2", {
				amount: "150",
				transitDaysMin: "1",
				transitDaysMax: "1",
			}),
		];
		const rates = toProfileInput(draft, "TWD").zones[0]?.rates ?? [];
		expect(rates.map((r) => r.optionId)).toEqual(["1", "2"]);
		expect(rates[0]?.freeShippingThreshold).toMatchObject({
			units: BigInt(1000),
		});
		expect(rates[1]).not.toHaveProperty("freeShippingThreshold");
		expect(rates[1]?.transitDaysMax).toBe(1);
	});
	it("prices every amount in the currency it is given", () => {
		const draft = blankProfile("標準", "台灣", true, "1");
		const rateDraft = draft.zones[0]?.rates[0];
		if (!rateDraft) throw new Error("rate missing");
		rateDraft.kind = ShippingRateKind.PER_ITEM;
		rateDraft.amount = "6";
		rateDraft.additionalItemAmount = "2";
		rateDraft.threshold = "100";
		const rate = toProfileInput(draft, "TWD").zones[0]?.rates[0];
		expect(rate?.amount).toMatchObject({ currencyCode: "TWD" });
		expect(rate?.additionalItemAmount).toMatchObject({ currencyCode: "TWD" });
		expect(rate?.freeShippingThreshold).toMatchObject({ currencyCode: "TWD" });
	});
	it("refuses a currency whose minor unit is not a whole unit instead of misreading the digits", () => {
		const draft = blankProfile("標準", "台灣", true, "1");
		const rateDraft = draft.zones[0]?.rates[0];
		if (!rateDraft) throw new Error("rate missing");
		rateDraft.amount = "100";
		expect(() => toProfileInput(draft, "USD")).toThrow(MoneyError);
	});
	it("omits profileId for a new profile and members for rest of world", () => {
		const draft = blankProfile("a", "b", false, "1");
		draft.zones.push(
			blankZone({
				name: "其他",
				isRestOfWorld: true,
				rates: [blankRate("1", { amount: "100" })],
				members: [memberOf("JP", "", "")],
			}),
		);
		const input = toProfileInput(draft, "TWD");
		expect(input).not.toHaveProperty("profileId");
		expect(input.zones[1]?.members).toEqual([]);
	});
});

describe("server errors", () => {
	it("maps server field paths to the matching zone and rate", () => {
		const fields = {
			"profile.zones[1].members": "重疊",
			"profile.zones[0].rates[1].amount": "太大",
		};
		expect(zoneServerErrors(fields, 1)).toEqual({ members: "重疊" });
		expect(zoneServerErrors(fields, 0)).toEqual({ rates: "太大" });
		expect(zoneServerErrors(fields, 2)).toEqual({});
		expect(rateServerErrors(fields, 0, 1)).toEqual({ amount: "太大" });
		expect(rateServerErrors(fields, 0, 0)).toEqual({});
	});
	it("maps handling days on the profile", () => {
		expect(
			profileServerErrors({ "profile.handling_days": "1–7" }).handlingDays,
		).toBe("1–7");
	});
});

describe("membersConflict", () => {
	it("flags template members that fall inside a destination already in another zone", () => {
		const offshore = [memberOf("TW", "10016", ""), memberOf("TW", "09020", "")];
		expect(membersConflict(offshore, [memberOf("TW", "", "")])).toBe(true);
		expect(membersConflict(offshore, [memberOf("JP", "", "")])).toBe(false);
	});
	it("flags members that overlap each other", () => {
		expect(
			membersConflict(
				[memberOf("TW", "10016", ""), memberOf("TW", "10016", "x")],
				[],
			),
		).toBe(true);
	});
});

describe("withLatestEtag", () => {
	it("adopts the server etag and keeps what the seller typed", () => {
		const draft = blankProfile("我的名稱", "台灣", true, "1");
		draft.etag = "1";
		const next = withLatestEtag(draft, { etag: "4" });
		expect(next.etag).toBe("4");
		expect(next.name).toBe("我的名稱");
		expect(next.zones).toBe(draft.zones);
	});
});

describe("rateText", () => {
	const labels = {
		perItem: (v: { first: string; more: string }) => `${v.first}+${v.more}`,
		flat: (v: { amount: string }) => v.amount,
		freeAbove: (v: { amount: string }) => `free ${v.amount}`,
	};
	it("formats the preview in the store currency", () => {
		const rate = blankRate("1", { amount: "60", threshold: "1000" });
		expect(rateText(rate, "TWD", labels)).toBe("NT$ 60 · free NT$ 1,000");
	});
	it("rejects a preview in a currency with decimals", () => {
		expect(() => rateText(onlyRate(validZone()), "USD", labels)).toThrow(
			MoneyError,
		);
	});
});
