import { createClient } from "@connectrpc/connect";
import { CatalogPublicService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { type PublicTransportOptions, publicTransport } from "./transport";

export function catalogPublicClient(opts?: PublicTransportOptions) {
	return createClient(CatalogPublicService, publicTransport(opts));
}
