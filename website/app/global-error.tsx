"use client";

import * as Sentry from "@sentry/nextjs";
import * as React from "react";
import { errorRef } from "@/lib/errors/coded";
import { errorRefTextFor } from "@/lib/i18n/error-ref-text";
import { defaultLocale } from "@/lib/intl/locales";
import { splitLocale } from "@/lib/intl/paths";

export default function GlobalError({
	error,
	reset,
}: {
	error: Error & { digest?: string };
	reset: () => void;
}) {
	React.useEffect(() => {
		Sentry.captureException(error);
	}, [error]);
	const locale =
		typeof window === "undefined"
			? defaultLocale
			: (splitLocale(window.location.pathname).locale ?? defaultLocale);
	return (
		<html lang={locale}>
			<body
				style={{
					margin: 0,
					minHeight: "100vh",
					display: "grid",
					placeItems: "center",
					background: "#f8f6ef",
					color: "#1f2933",
					fontFamily:
						"'PingFang TC', 'Noto Sans TC', system-ui, -apple-system, sans-serif",
					textAlign: "center",
					padding: 24,
				}}
			>
				<div>
					<h1 style={{ margin: 0, fontSize: "1.5rem", fontWeight: 700 }}>
						{errorRefTextFor(locale, errorRef("shell.globalTitle"))}
					</h1>
					<p
						style={{
							margin: "12px 0 0",
							fontSize: "0.875rem",
							lineHeight: 1.7,
							color: "#616e7c",
						}}
					>
						{errorRefTextFor(locale, errorRef("shell.globalDescription"))}
					</p>
					<button
						type="button"
						onClick={reset}
						style={{
							marginTop: 24,
							minHeight: 44,
							padding: "0 28px",
							borderRadius: 999,
							border: "1px solid #b8441f",
							background: "#b8441f",
							color: "#fffdf7",
							fontSize: "0.875rem",
							fontWeight: 600,
							cursor: "pointer",
						}}
					>
						{errorRefTextFor(locale, errorRef("shell.globalReload"))}
					</button>
					{error.digest ? (
						<p
							style={{ marginTop: 20, fontSize: "0.6875rem", color: "#616e7c" }}
						>
							{errorRefTextFor(
								locale,
								errorRef("shell.errorDigest", { digest: error.digest }),
							)}
						</p>
					) : null}
				</div>
			</body>
		</html>
	);
}
