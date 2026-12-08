import { forwardDelegated, numericSegment } from "../../../../_forward";

type RouteContext = { params: Promise<{ storeId: string; productId: string }> };

export async function POST(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, productId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "POST",
		path: `/admin/sellers/${numericSegment(storeId)}/products/${numericSegment(productId)}/unpublish`,
		timeout: "mutation",
	}));
}
