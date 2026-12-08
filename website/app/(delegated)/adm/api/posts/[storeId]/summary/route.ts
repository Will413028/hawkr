import { forwardDelegatedConnect, numericSegment } from "../../../_forward";
import { summaryDto } from "../../_post-wire";

type RouteContext = { params: Promise<{ storeId: string }> };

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
			build: () => async (client, options) =>
				summaryDto(await client.getStoreSocialSummary({}, options)),
		};
	});
}
