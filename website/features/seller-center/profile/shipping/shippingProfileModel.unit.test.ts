import { ShippingRateKind } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import {
	blankProfile,
	blankZone,
	memberOf,
	membersConflict,
	membersOverlap,
	overlapsAny,
	profileProblem,
	toProfileInput,
	withLatestEtag,
	zoneProblems,
	zoneRateText,
	zoneServerErrors,
} from "./shippingProfileModel";

function validZone() {
	return blankZone({
		name: "台灣",
		members: [memberOf("TW", "", "")],
		amount: "60",
	});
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

describe("zoneProblems", () => {
	it("accepts a complete zone", () => {
		expect(zoneProblems(validZone())).toEqual([]);
	});
	it("rejects a threshold when the fee is 0", () => {
		expect(
			zoneProblems({ ...validZone(), amount: "0", threshold: "500" }),
		).toContain("threshold");
	});
	it("keeps handling days between 1 and 7", () => {
		expect(zoneProblems({ ...validZone(), handlingDays: "7" })).toEqual([]);
		expect(zoneProblems({ ...validZone(), handlingDays: "8" })).toContain(
			"handlingDays",
		);
		expect(zoneProblems({ ...validZone(), handlingDays: "0" })).toContain(
			"handlingDays",
		);
	});
	it("requires the additional item fee for per-item rates", () => {
		expect(
			zoneProblems({ ...validZone(), kind: ShippingRateKind.PER_ITEM }),
		).toContain("additionalItemAmount");
	});
	it("requires transit max not below min", () => {
		expect(
			zoneProblems({
				...validZone(),
				transitDaysMin: "5",
				transitDaysMax: "2",
			}),
		).toContain("transitDays");
	});
	it("needs destinations unless the zone is the rest of the world", () => {
		expect(zoneProblems({ ...validZone(), members: [] })).toContain("members");
		expect(
			zoneProblems({ ...validZone(), members: [], isRestOfWorld: true }),
		).toEqual([]);
	});
});

describe("toProfileInput", () => {
	it("sends the whole group with money in minor units", () => {
		const draft = blankProfile("標準", "台灣", true);
		const zone = draft.zones[0];
		if (!zone) throw new Error("zone missing");
		zone.amount = "60";
		zone.threshold = "1000";
		const input = toProfileInput(draft, "TWD");
		expect(input.name).toBe("標準");
		expect(input.isDefault).toBe(true);
		expect(input.zones).toHaveLength(1);
		const rate = input.zones[0]?.rate;
		expect(rate?.amount).toMatchObject({
			currencyCode: "TWD",
			units: BigInt(60),
		});
		expect(rate?.freeShippingThreshold).toMatchObject({ units: BigInt(1000) });
		expect(rate).not.toHaveProperty("additionalItemAmount");
		expect(profileProblem(draft)).toBe(false);
	});
	it("prices every amount in the currency it is given", () => {
		const draft = blankProfile("標準", "台灣", true);
		const zone = draft.zones[0];
		if (!zone) throw new Error("zone missing");
		zone.kind = ShippingRateKind.PER_ITEM;
		zone.amount = "6";
		zone.additionalItemAmount = "2";
		zone.threshold = "100";
		const rate = toProfileInput(draft, "TWD").zones[0]?.rate;
		expect(rate?.amount).toMatchObject({ currencyCode: "TWD" });
		expect(rate?.additionalItemAmount).toMatchObject({ currencyCode: "TWD" });
		expect(rate?.freeShippingThreshold).toMatchObject({ currencyCode: "TWD" });
	});
	it("refuses a currency whose minor unit is not a whole unit instead of misreading the digits", () => {
		const draft = blankProfile("標準", "台灣", true);
		const zone = draft.zones[0];
		if (!zone) throw new Error("zone missing");
		zone.amount = "100";
		expect(() => toProfileInput(draft, "USD")).toThrow(MoneyError);
	});
	it("omits profileId for a new profile and members for rest of world", () => {
		const draft = blankProfile("a", "b", false);
		draft.zones.push(
			blankZone({
				name: "其他",
				isRestOfWorld: true,
				amount: "100",
				members: [memberOf("JP", "", "")],
			}),
		);
		const input = toProfileInput(draft, "TWD");
		expect(input).not.toHaveProperty("profileId");
		expect(input.zones[1]?.members).toEqual([]);
	});
});

describe("zoneServerErrors", () => {
	it("maps server field paths to the matching zone", () => {
		const fields = {
			"profile.zones[1].members": "重疊",
			"profile.zones[0].rate.amount": "太大",
		};
		expect(zoneServerErrors(fields, 1)).toEqual({ members: "重疊" });
		expect(zoneServerErrors(fields, 0)).toEqual({ amount: "太大" });
		expect(zoneServerErrors(fields, 2)).toEqual({});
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
		const draft = blankProfile("我的名稱", "台灣", true);
		draft.etag = "1";
		const next = withLatestEtag(draft, { etag: "4" });
		expect(next.etag).toBe("4");
		expect(next.name).toBe("我的名稱");
		expect(next.zones).toBe(draft.zones);
	});
});

describe("zoneRateText", () => {
	const labels = {
		perItem: (v: { first: string; more: string }) => `${v.first}+${v.more}`,
		flat: (v: { amount: string }) => v.amount,
		freeAbove: (v: { amount: string }) => `free ${v.amount}`,
	};
	it("formats the preview in the store currency", () => {
		const zone = validZone();
		zone.threshold = "1000";
		expect(zoneRateText(zone, "TWD", labels)).toBe("NT$ 60 · free NT$ 1,000");
	});
	it("refuses a currency whose minor unit is not a whole unit", () => {
		expect(() => zoneRateText(validZone(), "USD", labels)).toThrow(MoneyError);
	});
});
