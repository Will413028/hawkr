import "server-only";

import { headers } from "next/headers";
import { redirect } from "@/lib/intl/navigation";
import { verifySession } from "./dal";
import type { RequiredAccess } from "./redirect";
import { RETURN_PATH_HEADER } from "./return-path";
import type { Identity } from "./storage";
import { decideZone } from "./zone";

export async function requireZone(
	required: RequiredAccess,
): Promise<{ kind: "allow"; identity: Identity } | { kind: "unavailable" }> {
	const [session, requestHeaders] = await Promise.all([
		verifySession(),
		headers(),
	]);
	const decision = decideZone(
		required,
		session,
		requestHeaders.get(RETURN_PATH_HEADER),
	);
	if (decision.kind === "redirect") {
		redirect({ href: decision.href, locale: decision.locale });
	}
	if (decision.kind === "allow" && session.status === "signedIn") {
		return { kind: "allow", identity: session.identity };
	}
	return { kind: "unavailable" };
}
