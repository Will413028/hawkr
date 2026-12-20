import { createClient, type Transport } from "@connectrpc/connect";
import {
	SellerAppService,
	type ShippingProfile,
	type ShippingZoneTemplate,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

type ProfileRequest = Parameters<
	ReturnType<
		typeof createClient<typeof SellerAppService>
	>["createMyShippingProfile"]
>[0];

export interface ShippingProfileRepo {
	list(): Promise<ShippingProfile[]>;
	get(profileId: string): Promise<ShippingProfile>;
	create(profile: ProfileRequest["profile"]): Promise<ShippingProfile>;
	update(profile: ProfileRequest["profile"]): Promise<ShippingProfile>;
	remove(profileId: string, etag: string): Promise<void>;
	templates(): Promise<ShippingZoneTemplate[]>;
}

function requireProfile(profile: ShippingProfile | undefined): ShippingProfile {
	if (profile === undefined) throw new Error("shipping profile missing");
	return profile;
}

export function createShippingProfileRepo(
	transport: Transport,
): ShippingProfileRepo {
	const client = createClient(SellerAppService, transport);
	return {
		async list() {
			return (await client.listMyShippingProfiles({})).profiles;
		},
		async get(profileId) {
			return requireProfile(
				(await client.getMyShippingProfile({ profileId })).profile,
			);
		},
		async create(profile) {
			return requireProfile(
				(await client.createMyShippingProfile({ profile })).profile,
			);
		},
		async update(profile) {
			return requireProfile(
				(await client.updateMyShippingProfile({ profile })).profile,
			);
		},
		async remove(profileId, etag) {
			await client.deleteMyShippingProfile({ profileId, etag });
		},
		async templates() {
			return (await client.listShippingZoneTemplates({})).templates;
		},
	};
}
