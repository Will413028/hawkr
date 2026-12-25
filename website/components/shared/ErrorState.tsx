"use client";

import * as Sentry from "@sentry/nextjs";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import StatusPageLayout, {
	STATUS_PAGE_GHOST_ACTION_CLASS,
	STATUS_PAGE_PRIMARY_ACTION_CLASS,
} from "@/components/shared/StatusPageLayout";

interface ErrorStateProps {
	error: Error & { digest?: string };
	reset: () => void;
	title?: string;
	description?: React.ReactNode;

	homeHref?: string;
	homeLabel?: string;

	reportToSentry?: boolean;
}

export default function ErrorState({
	error,
	reset,
	title,
	description,
	homeHref = "/",
	homeLabel,
	reportToSentry = true,
}: ErrorStateProps) {
	const te = useTranslations("errors.shell");
	React.useEffect(() => {
		console.error(error);
		if (reportToSentry) Sentry.captureException(error);
	}, [error, reportToSentry]);

	return (
		<StatusPageLayout
			data-hk-route-terminal-ready="error"
			announce
			media={
				<AppIcon
					name="danger"
					size={216}
					className="size-full"
					style={{ color: "var(--hkui-primary)" }}
				/>
			}
			eyebrow={te("errorEyebrow")}
			title={title ?? te("errorTitle")}
			description={
				description ?? (
					<>
						{te("errorDescription")}
						<br />
						{te("errorHint")}
					</>
				)
			}
			actions={
				<>
					<button
						type="button"
						onClick={reset}
						className={STATUS_PAGE_PRIMARY_ACTION_CLASS}
					>
						{te("errorRetry")}
					</button>
					<Link href={homeHref} className={STATUS_PAGE_GHOST_ACTION_CLASS}>
						{homeLabel ?? te("errorHome")}
					</Link>
				</>
			}
			footnote={
				error.digest ? (
					<p className="m-0 mt-6 text-xs tracking-[0.04em] text-hk-faint">
						{te("errorDigest", { digest: error.digest })}
					</p>
				) : null
			}
		/>
	);
}
