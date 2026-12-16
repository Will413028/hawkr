import {
	forwardDelegated,
	numericSegment,
	orderNoSegment,
} from "../../../../_forward";

type RouteContext = { params: Promise<{ storeId: string; orderNo: string }> };

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, orderNo } = await context.params;
	return forwardDelegated(request, () => ({
		method: "GET",
		path: `/admin/sellers/${numericSegment(storeId)}/orders/${orderNoSegment(orderNo)}/recipient-contact`,
		timeout: "mutation",
	}));
}
