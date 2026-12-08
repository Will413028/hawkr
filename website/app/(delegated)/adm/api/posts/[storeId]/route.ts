import { forwardDelegatedConnect, numericSegment } from "../../_forward";
import {
	bodyRecord,
	createFields,
	listDto,
	mutationDto,
	operationOf,
	pageSizeOf,
	statusFilter,
} from "../_post-wire";

type RouteContext = { params: Promise<{ storeId: string }> };

const LIST_QUERY = ["page_size", "page_token", "status"] as const;

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId } = await context.params;
	return forwardDelegatedConnect(request, () => {
		const pathStoreId = numericSegment(storeId);
		return {
			storeId: pathStoreId,
			method: "GET",
			timeout: "mutation",
			query: LIST_QUERY,
			build: ({ query }) => {
				const request = {
					pageSize: pageSizeOf(query),
					pageToken: query.get("page_token") ?? "",
					status: statusFilter(query),
				};
				return async (client, options) => {
					const message = await client.listStorePosts(request, options);
					return listDto(message.posts, message.nextPageToken);
				};
			},
		};
	});
}

export async function POST(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId } = await context.params;
	return forwardDelegatedConnect(request, () => {
		const pathStoreId = numericSegment(storeId);
		return {
			storeId: pathStoreId,
			method: "POST",
			timeout: "mutation",
			build: (input) => {
				const body = bodyRecord(input);
				const operation = operationOf(input, body);
				const fields = createFields(body);
				return async (client, options) => {
					const message = await client.createStorePost(
						{ operation, ...fields },
						options,
					);
					return mutationDto(message.post, message.auditLogId);
				};
			},
		};
	});
}
