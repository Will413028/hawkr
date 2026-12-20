import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
	CreateMyShippingProfileResponseSchema,
	SellerAppService,
	ShippingProfileSchema,
	UpdateMyShippingProfileResponseSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { describe, expect, it } from "vitest";
import { createShippingProfileRepo } from "./shipping-profile";

function repoWithCalls() {
	const calls: string[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(SellerAppService, {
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
});
