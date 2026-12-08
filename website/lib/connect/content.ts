import { createClient } from "@connectrpc/connect";
import { ContentPublicService } from "@hawkr/api/gen/hawkr/content/v1alpha1/content_pb";
import { type PublicTransportOptions, publicTransport } from "./transport";

export function contentPublicClient(opts?: PublicTransportOptions) {
	return createClient(ContentPublicService, publicTransport(opts));
}
