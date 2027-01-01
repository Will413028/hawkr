import { resolveAppVersion } from "@hawkr/api/connect/client-identity";
import { withSentryConfig } from "@sentry/nextjs/config";
import type { NextConfig } from "next";
import { PHASE_PRODUCTION_BUILD } from "next/constants";
import "./src/services/backend";

function originOf(value: string | undefined): string {
	try {
		return value?.trim() ? new URL(value.trim()).origin : "";
	} catch {
		return "";
	}
}

const MEDIA_ORIGIN = originOf(process.env.NEXT_PUBLIC_MEDIA_BASE_URL);

const CONTENT_SECURITY_POLICY = [
	"default-src 'self'",
	"script-src 'self' 'wasm-unsafe-eval'",
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com",
	"font-src 'self' https://fonts.gstatic.com",
	["img-src 'self' data: blob:", MEDIA_ORIGIN].filter(Boolean).join(" "),
	"connect-src 'self'",
	"frame-ancestors 'none'",
	"base-uri 'self'",
	"form-action 'self'",
	"object-src 'none'",
	"report-uri /api/csp-report",
].join("; ");

const CSP_REPORT_ONLY = true;

const APP_VERSION = resolveAppVersion(process.env, false);

const nextConfig: NextConfig = {
	env: { NEXT_PUBLIC_APP_VERSION: APP_VERSION },
	transpilePackages: [
		"@hawkr/api",
		"@hawkr/icons",
		"@hawkr/twaddr",
		"@hawkr/ui-text",
	],
	poweredByHeader: false,
	async headers() {
		const headers = [
			{
				key: "Cross-Origin-Opener-Policy",
				value: "same-origin-allow-popups",
			},
			{ key: "X-Content-Type-Options", value: "nosniff" },
			{ key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
			{ key: "X-Frame-Options", value: "DENY" },
			{
				key: "Permissions-Policy",
				value: "camera=(), microphone=(), geolocation=()",
			},
		];
		if (process.env.NODE_ENV === "production") {
			headers.push({
				key: CSP_REPORT_ONLY
					? "Content-Security-Policy-Report-Only"
					: "Content-Security-Policy",
				value: CSP_REPORT_ONLY
					? CONTENT_SECURITY_POLICY
					: `${CONTENT_SECURITY_POLICY}; upgrade-insecure-requests`,
			});
		}
		return [{ source: "/(.*)", headers }];
	},
	async redirects() {
		return [
			{
				source: "/admin/certification-audit",
				destination: "/admin/merchants",
				permanent: true,
			},
			{
				source: "/admin/certification-audit/:id",
				destination: "/admin/merchants",
				permanent: true,
			},
			{
				source: "/merchant/certification",
				destination: "/admin/merchants",
				permanent: true,
			},
			{
				source: "/merchant/certification/:id",
				destination: "/admin/merchants",
				permanent: true,
			},
			{
				source: "/admin/system-monitor",
				destination: "/admin",
				permanent: true,
			},
			{
				source: "/admin/admin-accounts",
				destination: "/admin",
				permanent: true,
			},
			{
				source: "/admin/sys-log",
				destination: "/admin",
				permanent: true,
			},
		];
	},
};

const exportedConfig = withSentryConfig(nextConfig, {
	org: process.env.SENTRY_ORG,
	project: process.env.SENTRY_PROJECT,
	silent: true,
	telemetry: false,
	widenClientFileUpload: false,
	release: { name: APP_VERSION },
	tunnelRoute: "/hkx-relay",
});

export default function config(phase: string): NextConfig {
	if (phase === PHASE_PRODUCTION_BUILD) {
		resolveAppVersion(process.env, process.env.NEXT_PUBLIC_APP_ENV === "prod");
	}
	return exportedConfig;
}
