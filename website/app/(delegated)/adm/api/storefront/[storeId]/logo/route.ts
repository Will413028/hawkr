import { refuseDelegatedWrite } from "../../../_forward";

export async function POST(request: Request): Promise<Response> {
	return refuseDelegatedWrite(request);
}
