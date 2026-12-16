import { forwardDelegated, numericSegment } from "../../_forward";

type RouteContext = { params: Promise<{ storeId: string }> };

const LIST_QUERY = [
	"page",
	"page_size",
	"status",
	"keyword",
	"date_from",
	"date_to",
] as const;

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "GET",
		path: `/admin/sellers/${numericSegment(storeId)}/orders`,
		timeout: "mutation",
		query: LIST_QUERY,
	}));
}
