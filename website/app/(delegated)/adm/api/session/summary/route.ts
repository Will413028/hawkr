import { forwardDelegated } from "../../_forward";

export async function GET(request: Request): Promise<Response> {
	return forwardDelegated(request, {
		method: "GET",
		path: "/admin/delegated-operations/current/summary",
		timeout: "session",
	});
}
