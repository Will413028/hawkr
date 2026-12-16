import { forwardDelegatedRpc } from "../../../_forward";

type RouteContext = { params: Promise<{ service: string; method: string }> };

export async function POST(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { service, method } = await context.params;
	return forwardDelegatedRpc(request, { service, method });
}
