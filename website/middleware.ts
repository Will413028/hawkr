import { NextRequest, NextResponse } from "next/server";
import createIntlMiddleware from "next-intl/middleware";
import { routing } from "@/i18n/routing";
import { requiredAccessForPath, workspaceOfPath } from "@/lib/auth/redirect";
import { RETURN_PATH_HEADER } from "@/lib/auth/return-path";
import { SESSION_COOKIE_NAME } from "@/lib/auth/session-cookie";
import { getEnv } from "@/lib/config/env";
import {
	isDedicatedWorkspaceHost,
	servesWorkspace,
} from "@/lib/config/workspace-host";
import {
	canonicalThreadPath,
	isMissingForumThread,
	lookupForumThread,
} from "@/lib/forum/thread-guard";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import { type AppLocale, defaultLocale } from "@/lib/intl/locales";
import {
	canonicalPathname,
	isLocaleRoutableFor,
	isMetadataImagePath,
	isNonLocalizedPath,
	routingPathname,
	splitLocale,
} from "@/lib/intl/paths";
import {
	lookupStore,
	resolveStorefrontRequest,
} from "@/lib/seller/storefront-guard";
import {
	isCanonicalHost,
	NOINDEX_HEADER_NAME,
	NOINDEX_HEADER_VALUE,
} from "@/lib/seo/canonical-host";
import { isLocaleNoindex } from "@/lib/seo/indexability";

const handleI18nRouting = createIntlMiddleware(routing);

function withHostIndexability(
	request: NextRequest,
	response: NextResponse,
): NextResponse {
	if (!getEnv().seoIndexable) return response;
	if (isCanonicalHost(request.headers.get("host"), getEnv().webOrigin)) {
		return response;
	}
	response.headers.set(NOINDEX_HEADER_NAME, NOINDEX_HEADER_VALUE);
	return response;
}

function withLocaleIndexability(
	response: NextResponse,
	pathname: string,
	locale: AppLocale,
): NextResponse {
	if (!getEnv().seoIndexable) return response;
	if (isLocaleNoindex(pathname, locale)) {
		response.headers.set(NOINDEX_HEADER_NAME, "noindex");
	}
	return response;
}

export async function siteMiddleware(
	request: NextRequest,
): Promise<NextResponse> {
	return withHostIndexability(
		request,
		refusedByWorkspaceHost(request)
			? notFoundResponse(request)
			: await route(request),
	);
}

function refusedByWorkspaceHost(request: NextRequest): boolean {
	const raw = request.nextUrl.pathname;
	const { pathname } = splitLocale(routingPathname(raw) ?? raw);
	const host = request.headers.get("host");
	return pathname === "/adm" || pathname.startsWith("/adm/")
		? !servesWorkspace(host)
		: isDedicatedWorkspaceHost(host);
}

export function middleware(request: NextRequest): Promise<NextResponse> {
	return siteMiddleware(request);
}

function pass(
	request: NextRequest,
	pathname: string,
	locale: AppLocale | null,
): NextResponse {
	return withLocaleIndexability(
		handleI18nRouting(request),
		pathname,
		locale ?? defaultLocale,
	);
}

function notFoundResponse(request: NextRequest): NextResponse {
	const notFoundUrl = request.nextUrl.clone();
	notFoundUrl.pathname = "/_not-found";
	return NextResponse.rewrite(notFoundUrl, { status: 404 });
}

async function route(request: NextRequest): Promise<NextResponse> {
	const routed = routingPathname(request.nextUrl.pathname);
	if (routed === null) return NextResponse.next();

	const canonical = canonicalPathname(request.nextUrl.pathname);
	if (canonical !== request.nextUrl.pathname) {
		const canonicalUrl = request.nextUrl.clone();
		canonicalUrl.pathname = canonical.replace(/^\/{2,}/, "/");
		return NextResponse.redirect(canonicalUrl, 308);
	}

	if (isNonLocalizedPath(routed)) return NextResponse.next();

	const { locale, prefix, pathname } = splitLocale(routed);

	if (locale === defaultLocale) {
		return isMetadataImagePath(pathname)
			? NextResponse.next()
			: handleI18nRouting(request);
	}

	if (locale && !isLocaleRoutableFor(locale, pathname)) {
		return notFoundResponse(request);
	}

	if (
		!getEnv().hawkrAgentEnabled &&
		pathname === "/account/messages" &&
		request.nextUrl.searchParams.has("requestId")
	) {
		const cleanUrl = request.nextUrl.clone();
		cleanUrl.searchParams.delete("requestId");
		return NextResponse.redirect(cleanUrl, 307);
	}

	if (pathname.startsWith("/sellers/")) {
		const visitorIp = getVisitorIp(request);
		const outcome = await resolveStorefrontRequest(pathname, (storeCode) =>
			lookupStore(storeCode, visitorIp),
		);
		if (outcome.kind === "not-found") {
			return notFoundResponse(request);
		}
		const threadPath = canonicalThreadPath(pathname);
		if (threadPath) {
			const threadUrl = request.nextUrl.clone();
			threadUrl.pathname = `${prefix}${threadPath}`;
			return NextResponse.redirect(threadUrl, 308);
		}
		const missing = await isMissingForumThread(
			pathname,
			outcome.storeId,
			(storeId, threadId) => lookupForumThread(storeId, threadId, visitorIp),
		);
		if (missing) return notFoundResponse(request);
		return pass(request, pathname, locale);
	}

	if (pathname === "/login") return pass(request, pathname, locale);

	const access = requiredAccessForPath(pathname);
	if (!access) return pass(request, pathname, locale);
	const returnPath = `${request.nextUrl.pathname.replace(/^\/{2,}/, "/")}${request.nextUrl.search}`;
	if (request.cookies.get(SESSION_COOKIE_NAME)?.value) {
		const headers = new Headers(request.headers);
		headers.set(RETURN_PATH_HEADER, returnPath);
		return pass(new NextRequest(request, { headers }), pathname, locale);
	}

	const loginUrl = request.nextUrl.clone();
	loginUrl.pathname = `${prefix}/login`;
	loginUrl.search = "";
	const role = workspaceOfPath(pathname);
	if (role) loginUrl.searchParams.set("role", role);
	loginUrl.searchParams.set("redirect", returnPath);
	return NextResponse.redirect(loginUrl);
}

export const config = {
	matcher: [
		"/((?!api/|adm/api/|_next/|(?:brand|placeholders)/|(?:robots\\.txt|sitemap\\.xml|manifest\\.webmanifest|icon\\.svg)$).*)",
	],
};
