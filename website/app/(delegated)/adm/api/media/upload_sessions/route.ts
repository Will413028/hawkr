import { MediaDelegatedService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { DelegatedRequestRejectedError } from "../../_csrf";
import { forwardDelegatedConnect } from "../../_forward";

interface BeginBody {
	size: unknown;
	contentType: unknown;
	md5: unknown;
}

export async function POST(request: Request): Promise<Response> {
	return forwardDelegatedConnect(request, {
		service: MediaDelegatedService,
		method: "POST",
		timeout: "mutation",
		build: ({ json }) => {
			const body = (json ?? {}) as BeginBody;
			if (
				typeof body.size !== "string" ||
				!/^[1-9][0-9]{0,15}$/.test(body.size) ||
				typeof body.contentType !== "string" ||
				typeof body.md5 !== "string"
			) {
				throw new DelegatedRequestRejectedError("INVALID_BODY", 400);
			}
			const size = BigInt(body.size);
			const { contentType, md5 } = body;
			return async (client, options) => {
				const res = await client.beginUpload(
					{ size, contentType, md5 },
					options,
				);
				return {
					stagedToken: res.stagedToken,
					uploadUrl: res.uploadUrl,
					uploadHeaders: res.uploadHeaders,
				};
			};
		},
	});
}
