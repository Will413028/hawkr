const IDENTITY_HEADER = "cf-access-jwt-assertion";

const IDENTITY_TOKEN_PATTERN = /^[\x21-\x7e]{1,16384}$/;

export function readAdminIdentity(
	headers: Pick<Headers, "get">,
): string | null {
	const asserted =
		headers.get(IDENTITY_HEADER) ??
		(process.env.NODE_ENV === "production"
			? null
			: process.env.ADMIN_DEV_TOKEN);
	return asserted && IDENTITY_TOKEN_PATTERN.test(asserted) ? asserted : null;
}
