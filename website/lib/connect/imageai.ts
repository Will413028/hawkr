import { createClient } from "@connectrpc/connect";
import { ImageAiAppService } from "@hawkr/api/gen/hawkr/imageai/v1alpha1/imageai_pb";
import { authedTransport } from "./transport";

export function imageAiAppClient() {
	return createClient(ImageAiAppService, authedTransport());
}
