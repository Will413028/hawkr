import {
	forwardDelegatedFile,
	secureUploadTokenSegment,
} from "../../../_forward";

type RouteContext = { params: Promise<{ token: string }> };

export async function GET(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { token } = await context.params;
	return forwardDelegatedFile(request, () => ({
		method: "GET",
		path: `/api/files/delegated/secure_uploads/${secureUploadTokenSegment(token)}`,
	}));
}
