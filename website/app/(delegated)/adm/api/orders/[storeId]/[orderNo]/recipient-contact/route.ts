import {
	forwardDelegated,
	numericSegment,
	orderNoSegment,
} from "../../../../_forward";

type RouteContext = { params: Promise<{ storeId: string; orderNo: string }> };

const REVEAL_QUERY = ["operation_reason"] as const;

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { storeId, orderNo } = await context.params;
	return forwardDelegated(request, () => ({
		method: "GET",
		path: `/admin/sellers/${numericSegment(storeId)}/orders/${orderNoSegment(orderNo)}/recipient-contact`,
		timeout: "mutation",
		query: REVEAL_QUERY,
	}));
}
