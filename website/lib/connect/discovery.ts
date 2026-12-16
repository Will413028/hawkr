import { createClient } from "@connectrpc/connect";
import { DiscoveryPublicService } from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import { type PublicTransportOptions, publicTransport } from "./transport";

export function discoveryPublicClient(opts?: PublicTransportOptions) {
	return createClient(DiscoveryPublicService, publicTransport(opts));
}
