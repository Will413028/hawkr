import { forwardDelegated, numericSegment } from "../../../_forward";

type RouteContext = { params: Promise<{ storeId: string; productId: string }> };

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, productId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "GET",
		path: `/admin/sellers/${numericSegment(storeId)}/products/${numericSegment(productId)}`,
		timeout: "mutation",
	}));
}

export async function PATCH(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, productId } = await context.params;
	return forwardDelegated(request, () => ({
		method: "PATCH",
		path: `/admin/sellers/${numericSegment(storeId)}/products/${numericSegment(productId)}`,
		timeout: "mutation",
	}));
}
