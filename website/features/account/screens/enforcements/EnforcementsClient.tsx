"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { ScEmpty, ScEmptyTitle } from "@/components/shared/ScPrimitives";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { useMyEnforcements } from "@/features/enforcement/hooks";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { EnforcementFacts, EnforcementHeading } from "./EnforcementViewParts";

export default function EnforcementsClient() {
	const t = useTranslations("account.enforcements");
	const tReport = useTranslations("report");
	const defaults = useDefaultErrorText();
	const {
		enforcements,
		loading,
		error,
		hasMore,
		loadingMore,
		loadMore,
		refetch,
	} = useMyEnforcements();
	const nextPageFailed = error != null && enforcements.length > 0;

	return (
		<SellerPageShell title={t("title")}>
			{error && enforcements.length === 0 ? (
				<div className="flex flex-col items-start gap-2">
					<p className="m-0 text-sm font-semibold text-danger-700" role="alert">
						{errorText(error, defaults)}
					</p>
					<Button variant="bordered" color="default" onClick={refetch}>
						{tReport("retry")}
					</Button>
				</div>
			) : loading ? (
				<p className="text-sm text-foreground-soft">{tReport("loading")}</p>
			) : enforcements.length === 0 && !hasMore ? (
				<ScEmpty>
					<ScEmptyTitle>{t("empty")}</ScEmptyTitle>
				</ScEmpty>
			) : (
				<>
					<ul className="m-0 flex list-none flex-col gap-3 p-0">
						{enforcements.map((item) => (
							<li key={item.id}>
								<Link
									href={`/account/enforcements/${encodeURIComponent(item.id)}`}
									className="block no-underline"
								>
									<div className="flex flex-col gap-1.5 rounded-hkui-lg border border-divider bg-content1 p-4">
										<EnforcementHeading item={item} />
										<EnforcementFacts item={item} />
									</div>
								</Link>
							</li>
						))}
					</ul>
					{nextPageFailed ? (
						<p
							className="m-0 text-sm font-semibold text-danger-700"
							role="alert"
						>
							{errorText(error, defaults)}
						</p>
					) : null}
					{hasMore ? (
						<Button
							variant="bordered"
							color="default"
							onClick={loadMore}
							isLoading={loadingMore}
							loadingLabel={tReport("loading")}
						>
							{tReport("loadMore")}
						</Button>
					) : null}
				</>
			)}
		</SellerPageShell>
	);
}
