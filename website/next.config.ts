import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { resolveAppVersion } from "@hawkr/api/connect/client-identity";
import bundleAnalyzer from "@next/bundle-analyzer";
import { withSentryConfig } from "@sentry/nextjs/config";
import type { NextConfig } from "next";
import { PHASE_PRODUCTION_BUILD } from "next/constants";
import createNextIntlPlugin from "next-intl/plugin";
import { apiProxyRewrites } from "./lib/api/local-proxy";
import { getEnv } from "./lib/config/env";
import {
	assertWorkspaceConfigured,
	workspaceHostRewrites,
} from "./lib/config/workspace-host";
import { allRoutableLocales, defaultLocale } from "./lib/intl/locales";
import { isNonLocalizedPath } from "./lib/intl/paths";
import {
	buildContentSecurityPolicy,
	originOf,
	parseUploadOrigins,
	uniqueOrigins,
} from "./lib/security/csp";
import { PRIVATE_PREFIXES } from "./lib/seo/indexability";

assertWorkspaceConfigured(getEnv().flavor);

const APP_VERSION = resolveAppVersion(process.env, false);

const projectRoot = dirname(fileURLToPath(import.meta.url));
const workspaceRoot = resolve(projectRoot, "..");
const withBundleAnalyzer = bundleAnalyzer({
	enabled: process.env.ANALYZE === "true",
});
const withNextIntl = createNextIntlPlugin("./i18n/request.ts");
const isAnalyzeBuild = process.env.ANALYZE === "true";
const HAWKR_AGENT_ENABLED = getEnv().hawkrAgentEnabled;

const MEDIA_ORIGIN = originOf(getEnv().mediaBaseUrl);
const IMAGE_REMOTE_PATTERNS: NonNullable<
	NonNullable<NextConfig["images"]>["remotePatterns"]
> = MEDIA_ORIGIN
	? [
			{
				protocol: MEDIA_ORIGIN.startsWith("http:") ? "http" : "https",
				hostname: new URL(MEDIA_ORIGIN).hostname,
			},
		]
	: [];

const APP_CONNECT_ORIGINS = uniqueOrigins([
	MEDIA_ORIGIN,
	originOf(process.env.NEXT_PUBLIC_SENTRY_DSN),
]);

const UPLOAD_ORIGINS = parseUploadOrigins(process.env.MEDIA_UPLOAD_ORIGINS);

const CONTENT_SECURITY_POLICY = buildContentSecurityPolicy({
	appConnectOrigins: APP_CONNECT_ORIGINS,
	uploadOrigins: UPLOAD_ORIGINS,
});

const CSP_REPORT_ONLY = process.env.CSP_MODE !== "enforce";

const IS_E2E_HARNESS = Boolean(process.env.PLAYWRIGHT_PORT);

const NOINDEX_HEADERS = getEnv().seoIndexable
	? []
	: [{ key: "X-Robots-Tag", value: "noindex, nofollow" }];

const SECURITY_HEADERS = [
	{ key: "X-Content-Type-Options", value: "nosniff" },
	{ key: "X-Frame-Options", value: "SAMEORIGIN" },
	{ key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
	{
		key: "Permissions-Policy",
		value: "camera=(), microphone=(), geolocation=(self)",
	},
	...NOINDEX_HEADERS,
	...(process.env.NODE_ENV === "production"
		? [
				{
					key: CSP_REPORT_ONLY
						? "Content-Security-Policy-Report-Only"
						: "Content-Security-Policy",
					value: CSP_REPORT_ONLY
						? CONTENT_SECURITY_POLICY
						: IS_E2E_HARNESS
							? CONTENT_SECURITY_POLICY
							: `${CONTENT_SECURITY_POLICY}; upgrade-insecure-requests`,
				},
			]
		: []),
];

const PAGE_RESPONSE_CACHE_HEADERS = [
	{
		key: "Cache-Control",
		value: "private, no-cache, max-age=0, must-revalidate",
	},
];

const PRIVATE_RESPONSE_CACHE_HEADERS = [
	{
		key: "Cache-Control",
		value: "private, no-cache, no-store, max-age=0, must-revalidate",
	},
];
const NO_STORE_ROUTE_PREFIXES = [
	...PRIVATE_PREFIXES,
	"/adm",
	"/quote-confirm",
	"/seller/onboarding",
	"/api",
	"/sentinel",
] as const;
const privateRouteSource = (
	prefixes: readonly string[],
	localePrefix = "",
): string =>
	`${localePrefix}/(${prefixes.map((prefix) => prefix.slice(1)).join("|")})(/.*)?`;
const PRIVATE_ROUTE_SOURCE = privateRouteSource(NO_STORE_ROUTE_PREFIXES);

const NON_DEFAULT_LOCALES = allRoutableLocales().filter(
	(locale) => locale !== defaultLocale,
);

const LOCALIZED_NO_STORE_PREFIXES = NO_STORE_ROUTE_PREFIXES.filter(
	(prefix) => !isNonLocalizedPath(prefix),
);

interface RedirectRule {
	source: string;
	destination: string;
	permanent: boolean;
	has?: { type: "query"; key: string }[];
}

function withLocalizedRedirects(
	rules: readonly RedirectRule[],
): RedirectRule[] {
	return [
		...rules,
		...NON_DEFAULT_LOCALES.flatMap((locale) =>
			rules.map((rule) => ({
				...rule,
				source: `/${locale}${rule.source}`,
				destination:
					rule.destination === "/"
						? `/${locale}`
						: `/${locale}${rule.destination}`,
			})),
		),
	];
}

const REQUEST_SHAPES_WITHOUT_A_DOCUMENT_RULE = [
	{ type: "header" as const, key: "accept", value: ".*text/html.*" },
	{ type: "header" as const, key: "rsc", value: "1" },
];

const nextConfig: NextConfig = {
	env: { NEXT_PUBLIC_APP_VERSION: APP_VERSION },
	transpilePackages: [
		"@hawkr/api",
		"@hawkr/icons",
		"@hawkr/twaddr",
		"@hawkr/ui-text",
	],
	turbopack: { root: workspaceRoot },
	outputFileTracingRoot: workspaceRoot,
	devIndicators: false,

	experimental: { globalNotFound: true },
	cacheComponents: true,
	images: {
		loader: "custom",
		loaderFile: "./lib/media/ossImageLoader.ts",
		qualities: [70, 75],
		remotePatterns: IMAGE_REMOTE_PATTERNS,
	},

	async headers() {
		return [
			{
				source: "/(.*)",
				has: [{ type: "header", key: "accept", value: ".*text/html.*" }],
				headers: PAGE_RESPONSE_CACHE_HEADERS,
			},
			{
				source: "/(.*)",
				has: [{ type: "header", key: "rsc", value: "1" }],
				headers: PAGE_RESPONSE_CACHE_HEADERS,
			},
			{
				source: "/(.*)",
				missing: REQUEST_SHAPES_WITHOUT_A_DOCUMENT_RULE,
				headers: PAGE_RESPONSE_CACHE_HEADERS,
			},
			{
				source: PRIVATE_ROUTE_SOURCE,
				headers: PRIVATE_RESPONSE_CACHE_HEADERS,
			},
			...NON_DEFAULT_LOCALES.map((locale) => ({
				source: privateRouteSource(LOCALIZED_NO_STORE_PREFIXES, `/${locale}`),
				headers: PRIVATE_RESPONSE_CACHE_HEADERS,
			})),
			{ source: "/(.*)", headers: SECURITY_HEADERS },
			{
				source: "/_next/static/:path*",
				headers: [
					{
						key: "Cache-Control",
						value: "public, max-age=31536000, immutable",
					},
				],
			},
		];
	},

	async rewrites() {
		return {
			beforeFiles: [...workspaceHostRewrites(), ...apiProxyRewrites()],
			afterFiles: [
				{
					source:
						"/.well-known/apple-developer-merchantid-domain-association.txt",
					destination: "/api/apple-pay/domain-association",
				},
				{
					source: "/.well-known/apple-developer-merchantid-domain-association",
					destination: "/api/apple-pay/domain-association",
				},
			],
			fallback: [],
		};
	},

	async redirects() {
		const pageRedirects: RedirectRule[] = [
			...(!HAWKR_AGENT_ENABLED
				? [
						{
							source: "/account/messages/assistant/:path*",
							has: [{ type: "query" as const, key: "requestId" }],
							destination: "/account/messages?requestId=",
							permanent: false,
						},
						{
							source: "/account/messages/assistant/:path*",
							destination: "/account/messages",
							permanent: false,
						},
						{
							source: "/account/find-sellers",
							destination: "/account/messages",
							permanent: false,
						},
					]
				: []),
			{ source: "/products", destination: "/market/products", permanent: true },
			{ source: "/farmers", destination: "/market/products", permanent: true },
			{ source: "/sellers", destination: "/market/products", permanent: true },
			{ source: "/explore", destination: "/feed", permanent: true },
			{ source: "/daily-posts", destination: "/feed", permanent: true },
			{ source: "/market", destination: "/market/products", permanent: true },
			{
				source: "/market/sellers",
				destination: "/market/products",
				permanent: true,
			},
			{ source: "/seasonal", destination: "/market/products", permanent: true },
			{ source: "/topics", destination: "/feed", permanent: true },
			{ source: "/education", destination: "/feed", permanent: true },
			{
				source: "/account/messages/assistant/new",
				destination: "/account/messages/assistant/procurement",
				permanent: false,
			},
			{
				source: "/account/find-sellers",
				destination: "/account/messages/assistant/procurement",
				permanent: false,
			},
		];

		return [
			...withLocalizedRedirects(pageRedirects),
			{
				source: "/adm/:sessionId((?!unavailable$|api$)[A-Za-z0-9_-]{1,64})",
				destination: "/adm/:sessionId/products",
				permanent: false,
			},
		];
	},
};

const configWithPlugins = withNextIntl(withBundleAnalyzer(nextConfig));

const exportedConfig = isAnalyzeBuild
	? configWithPlugins
	: withSentryConfig(configWithPlugins, {
			org: process.env.SENTRY_ORG,
			project: process.env.SENTRY_PROJECT,
			silent: true,
			telemetry: false,
			widenClientFileUpload: true,
			release: { name: APP_VERSION },
		});

export default function config(phase: string): NextConfig {
	if (phase === PHASE_PRODUCTION_BUILD) {
		resolveAppVersion(process.env, getEnv().flavor === "prod");
	}
	return exportedConfig;
}
