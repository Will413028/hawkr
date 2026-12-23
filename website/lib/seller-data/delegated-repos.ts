import { createClient } from "@connectrpc/connect";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { delegatedTransport } from "@/lib/connect/transport";
import { createMediaUploadRepo } from "@/lib/media/upload";
import {
	createSellerPostRepo,
	createSellerStorefrontRepo,
	type SellerPostRepo,
} from "@/lib/seller/repo";
import type { SellerDataRepos } from "./scope";

export function delegatedPostRepo(): SellerPostRepo {
	return createSellerPostRepo(() =>
		createClient(SocialAppService, delegatedTransport()),
	);
}

export function createDelegatedRepos(): SellerDataRepos {
	return {
		storefront: createSellerStorefrontRepo(() =>
			createClient(SellerAppService, delegatedTransport()),
		),
		posts: delegatedPostRepo(),
		media: createMediaUploadRepo(() =>
			createClient(MediaAppService, delegatedTransport()),
		),
	};
}
