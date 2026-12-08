import {
	forwardDelegatedConnect,
	numericSegment,
	postIdSegment,
} from "../../../../_forward";
import {
	bodyRecord,
	etagOf,
	mutationDto,
	operationOf,
	scheduleOf,
} from "../../../_post-wire";

type RouteContext = { params: Promise<{ storeId: string; postId: string }> };

export async function POST(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, postId } = await context.params;
	return forwardDelegatedConnect(request, () => {
		const pathStoreId = numericSegment(storeId);
		const pathPostId = postIdSegment(postId);
		return {
			storeId: pathStoreId,
			method: "POST",
			timeout: "mutation",
			build: (input) => {
				const body = bodyRecord(input);
				const operation = operationOf(input, body);
				const etag = etagOf(body);
				const publishTime = scheduleOf(body);
				if (publishTime !== undefined) {
					return async (client, options) => {
						const message = await client.scheduleStorePost(
							{ operation, postId: pathPostId, etag, publishTime },
							options,
						);
						return mutationDto(message.post, message.auditLogId);
					};
				}
				return async (client, options) => {
					const message = await client.publishStorePost(
						{ operation, postId: pathPostId, etag },
						options,
					);
					return mutationDto(message.post, message.auditLogId);
				};
			},
		};
	});
}
