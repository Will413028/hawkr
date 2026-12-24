import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
	CreateMyShippingOptionResponseSchema,
	CreateMyShippingProfileResponseSchema,
	ListMyShippingOptionsResponseSchema,
	ListShippingZoneTemplatesResponseSchema,
	SellerAppService,
	ShippingOptionSchema,
	ShippingProfileSchema,
	UpdateMyShippingProfileResponseSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import { createShippingProfileRepo } from "./shipping-profile";

function repoWithCalls() {
	const calls: string[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(SellerAppService, {
			listMyShippingOptions() {
				calls.push("listOptions");
				return create(ListMyShippingOptionsResponseSchema, {
					options: [
						create(ShippingOptionSchema, { optionId: "1", name: "標準運費" }),
					],
				});
			},
			createMyShippingOption(req) {
				calls.push(`createOption:${req.option?.name}`);
				return create(CreateMyShippingOptionResponseSchema, {
					option: create(ShippingOptionSchema, {
						optionId: "2",
						name: req.option?.name ?? "",
					}),
				});
			},
			deleteMyShippingOption(req) {
				calls.push(`removeOption:${req.optionId}:${req.etag}`);
				return {};
			},
			listShippingZoneTemplates() {
				return create(ListShippingZoneTemplatesResponseSchema, {
					enabledRegionCodes: ["TW", "JP"],
				});
			},
			createMyShippingProfile(req) {
				calls.push(`create:${req.profile?.name}:${req.profile?.etag}`);
				return create(CreateMyShippingProfileResponseSchema, {
					profile: create(ShippingProfileSchema, {
						profileId: "1",
						name: req.profile?.name ?? "",
						etag: "1",
					}),
				});
			},
			updateMyShippingProfile(req) {
				calls.push(`update:${req.profile?.profileId}:${req.profile?.etag}`);
				return create(UpdateMyShippingProfileResponseSchema, {
					profile: create(ShippingProfileSchema, {
						profileId: req.profile?.profileId ?? "",
						name: req.profile?.name ?? "",
						etag: "2",
					}),
				});
			},
		});
	});
	return { calls, repo: createShippingProfileRepo(transport) };
}

describe("shipping profile repo", () => {
	it("hands over the enabled countries with the zone templates", async () => {
		const { repo } = repoWithCalls();
		expect(await repo.templates()).toEqual({
			templates: [],
			enabledRegionCodes: ["TW", "JP"],
		});
	});

	it("creates through CreateMyShippingProfile without an etag", async () => {
		const { calls, repo } = repoWithCalls();
		const saved = await repo.create({ name: "標準" });
		expect(calls).toEqual(["create:標準:"]);
		expect(saved.etag).toBe("1");
	});

	it("updates through UpdateMyShippingProfile with the profile id and etag", async () => {
		const { calls, repo } = repoWithCalls();
		const saved = await repo.update({
			profileId: "7",
			name: "標準",
			etag: "1",
		});
		expect(calls).toEqual(["update:7:1"]);
		expect(saved.etag).toBe("2");
	});

	it("lists, creates and deletes shipping options", async () => {
		const { calls, repo } = repoWithCalls();
		expect((await repo.listOptions()).map((o) => o.name)).toEqual(["標準運費"]);
		expect((await repo.createOption({ name: "快遞" })).optionId).toBe("2");
		await repo.removeOption("2", "5");
		expect(calls).toEqual([
			"listOptions",
			"createOption:快遞",
			"removeOption:2:5",
		]);
	});
});
