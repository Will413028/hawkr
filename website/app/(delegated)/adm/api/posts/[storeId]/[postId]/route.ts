import {
	forwardDelegatedConnect,
	numericSegment,
	postIdSegment,
} from "../../../_forward";
import {
	bodyRecord,
	etagOf,
	mutationDto,
	operationOf,
	postDto,
	updateFields,
} from "../../_post-wire";

type RouteContext = { params: Promise<{ storeId: string; postId: string }> };

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, postId } = await context.params;
	return forwardDelegatedConnect(request, () => {
		const pathStoreId = numericSegment(storeId);
		const id = postIdSegment(postId);
		return {
			storeId: pathStoreId,
			method: "GET",
			timeout: "mutation",
			build: () => async (client, options) => {
				const message = await client.getStorePost({ postId: id }, options);
				return message.post ? postDto(message.post) : null;
			},
		};
	});
}

export async function PATCH(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, postId } = await context.params;
	return forwardDelegatedConnect(request, () => {
		const pathStoreId = numericSegment(storeId);
		const id = postIdSegment(postId);
		return {
			storeId: pathStoreId,
			method: "PATCH",
			timeout: "mutation",
			build: (input) => {
				const body = bodyRecord(input);
				const operation = operationOf(input, body);
				const { post, updateMask } = updateFields(id, etagOf(body), body);
				return async (client, options) => {
					const message = await client.updateStorePost(
						{ operation, post, updateMask },
						options,
					);
					return mutationDto(message.post, message.auditLogId);
				};
			},
		};
	});
}
