"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import { Button } from "@/components/ui";
import styles from "@/styles/features/procurement-assistant/buyer-quote-compare.module.css";
import BuyerQuoteComparison from "./BuyerQuoteComparison";
import { useBuyerQuoteComparison } from "./useBuyerQuoteComparison";
import type { RfqRuntimeSnapshot } from "./useRfqRuntimeSnapshot";

interface QuoteComparePanelProps {
	conversationId: string | null;
	requestId: string;
	runtime: RfqRuntimeSnapshot;
}

function Loading() {
	const t = useTranslations("procurementAssistant");
	return (
		<section className={styles.panel} role="status">
			<p className={styles.empty}>{t("quoteCompareLoading")}</p>
		</section>
	);
}

function LoadError({
	detail,
	onRetry,
}: {
	detail: string;
	onRetry: () => void;
}) {
	const t = useTranslations("procurementAssistant");
	const common = useTranslations("common");
	return (
		<section className={styles.panel}>
			<div className={styles.notice} data-tone="warning" role="alert">
				<AppIcon name="warning" size={18} aria-hidden="true" />
				<div>
					<strong>{t("quoteCompareFailed")}</strong>
					<p>{detail}</p>
				</div>
			</div>
			<Button variant="bordered" color="default" onClick={onRetry}>
				{common("retry")}
			</Button>
		</section>
	);
}

function Comparison({
	conversationId,
	requestId,
	publicationId,
}: {
	conversationId: string | null;
	requestId: string;
	publicationId: string | null;
}) {
	const { list, refresh, setShortlisted } = useBuyerQuoteComparison(
		requestId,
		publicationId,
	);
	if (list.status === "loading") return <Loading />;
	if (list.status === "error") {
		return (
			<LoadError detail={list.error.detail} onRetry={() => void refresh()} />
		);
	}
	return (
		<BuyerQuoteComparison
			requestId={requestId}
			conversationId={conversationId}
			responses={list.responses}
			onToggleShortlist={setShortlisted}
		/>
	);
}

export default function QuoteComparePanel({
	conversationId,
	requestId,
	runtime,
}: QuoteComparePanelProps) {
	const { state } = runtime;
	if (conversationId && state.status === "error") {
		return (
			<LoadError
				detail={state.error.detail}
				onRetry={() => void runtime.refresh()}
			/>
		);
	}
	if (conversationId && state.status !== "success") return <Loading />;
	return (
		<Comparison
			conversationId={conversationId}
			requestId={requestId}
			publicationId={runtime.publication?.publicationId ?? null}
		/>
	);
}
