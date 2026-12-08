import {
	chunkIndexSegment,
	forwardDelegatedFile,
	secureUploadTokenSegment,
} from "../../../../../_forward";

type RouteContext = { params: Promise<{ token: string; index: string }> };

export async function PUT(
	request: Request,
	context: RouteContext,
): Promise<Response> {
	const { token, index } = await context.params;
	return forwardDelegatedFile(request, () => ({
		method: "PUT",
		path: `/api/files/delegated/secure_uploads/${secureUploadTokenSegment(token)}/chunks/${chunkIndexSegment(index)}`,
	}));
}
