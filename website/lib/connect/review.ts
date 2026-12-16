import { createClient } from "@connectrpc/connect";
import {
	ReviewAppService,
	ReviewPublicService,
} from "@hawkr/api/gen/hawkr/review/v1alpha1/review_pb";
import {
	authedTransport,
	type PublicTransportOptions,
	publicTransport,
} from "./transport";

export function reviewPublicClient(opts?: PublicTransportOptions) {
	return createClient(ReviewPublicService, publicTransport(opts));
}

export function reviewAppClient() {
	return createClient(ReviewAppService, authedTransport());
}
