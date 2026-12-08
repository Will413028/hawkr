import { forwardDelegated, numericSegment } from "../../_forward";

type RouteContext = { params: Promise<{ storeId: string }> };

const LIST_QUERY = ["page", "page_size", "keyword", "status"] as const;

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "GET",
		path: `/admin/sellers/${numericSegment(storeId)}/products`,
		timeout: "mutation",
		query: LIST_QUERY,
	}));
}

export async function POST(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "POST",
		path: `/admin/sellers/${numericSegment(storeId)}/products`,
		timeout: "mutation",
	}));
}
