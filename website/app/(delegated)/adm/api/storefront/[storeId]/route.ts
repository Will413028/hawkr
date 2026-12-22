import { refuseDelegatedWrite } from "../../_forward";

export async function PATCH(request: Request): Promise<Response> {
	return refuseDelegatedWrite(request);
}
