import { createClient } from "@connectrpc/connect";
import {
	SocialAppService,
	SocialPublicService,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	authedTransport,
	optionalAuthTransport,
	type PublicTransportOptions,
	publicTransport,
} from "./transport";

export function socialPublicClient(opts?: PublicTransportOptions) {
	return createClient(SocialPublicService, publicTransport(opts));
}

export function socialViewerClient(opts?: PublicTransportOptions) {
	return createClient(SocialPublicService, optionalAuthTransport(opts));
}

export function socialAppClient() {
	return createClient(SocialAppService, authedTransport());
}
