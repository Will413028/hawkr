"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import { Button, Chip } from "@/components/ui";
import type { ProcurementCandidateSearch } from "./types";

type SearchStatus = "PENDING" | "SUCCEEDED" | "FAILED";

const SEARCH_STATUS_LABEL: Record<SearchStatus, string> = {
	PENDING: "搜尋中",
	SUCCEEDED: "已完成",
	FAILED: "失敗",
};

function searchStatusOf(
	candidateSet: ProcurementCandidateSearch | null,
): SearchStatus {
	if (!candidateSet) return "PENDING";
	if (candidateSet.status === "SUCCEEDED") return "SUCCEEDED";
	if (candidateSet.status === "FAILED" || candidateSet.status === "CANCELLED")
		return "FAILED";
	return "PENDING";
}

export function SearchPollErrorAlert({
	onRetryPolling,
}: {
	onRetryPolling: () => void;
}) {
	const te = useTranslations("errors.procurement");
	return (
		<div className="assistant-invalidated" role="alert">
			<AppIcon name="warning" size={20} aria-hidden="true" />
			<div>
				<strong>{te("searchPollTitle")}</strong>
				<p>{te("searchPollHint")}</p>
			</div>
			<Button variant="bordered" color="default" onClick={onRetryPolling}>
				重試
			</Button>
		</div>
	);
}

interface CandidateSearchProgressProps {
	candidateSet: ProcurementCandidateSearch | null;
	pollError: boolean;
	onRetryPolling: () => void;
}

export default function CandidateSearchProgress({
	candidateSet,
	pollError,
	onRetryPolling,
}: CandidateSearchProgressProps) {
	const t = useTranslations("procurementAssistant");
	const status = searchStatusOf(candidateSet);
	return (
		<section
			className="assistant-artifact assistant-progress"
			aria-labelledby="progress-title"
		>
			<header className="assistant-artifact__head">
				<div>
					<h2 id="progress-title">正在搜尋候選</h2>
				</div>
				<Chip variant="dot" color="primary" size="sm">
					搜尋中
				</Chip>
			</header>

			{pollError ? (
				<SearchPollErrorAlert onRetryPolling={onRetryPolling} />
			) : (
				<ol className="assistant-progress__list">
					<li data-status={status === "SUCCEEDED" ? "completed" : "current"}>
						<AppIcon
							name={status === "SUCCEEDED" ? "check" : "clock"}
							size={17}
							aria-hidden="true"
						/>
						<div>
							<strong>{t("searchProgressTitle")}</strong>
							<span>{SEARCH_STATUS_LABEL[status]}</span>
						</div>
					</li>
				</ol>
			)}
		</section>
	);
}
