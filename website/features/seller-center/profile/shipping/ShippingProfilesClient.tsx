"use client";

import type { ShippingProfile } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { useQuery } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import Button from "@/components/ui/Button";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { queryKeys } from "@/lib/query/keys";
import { useShippingProfileRepo } from "@/lib/seller-data/scope";
import ShippingOptionsSection from "./ShippingOptionsSection";

const BASE = "/seller-center/me/shipping";

export function profileSummary(
	profile: ShippingProfile,
	joiner: string,
): string {
	return profile.zones
		.map((zone) => {
			const first = zone.rates[0]?.amount;
			return first === undefined
				? zone.name
				: `${zone.name} ${formatMoney(first)}`;
		})
		.join(joiner);
}

export default function ShippingProfilesClient() {
	const t = useTranslations("sellerShippingProfiles");
	const identity = useQueryIdentity();
	const repo = useShippingProfileRepo();
	const query = useQuery({
		queryKey: queryKeys.seller.shippingProfiles(identity),
		queryFn: () => repo.list(),
		staleTime: 30_000,
	});
	const profiles = query.data ?? [];

	return (
		<SellerPageShell title={t("title")}>
			<ShippingOptionsSection />
			{query.isLoading ? <p role="status">{t("loading")}</p> : null}
			{query.error ? (
				<div role="alert">
					<p>{t("loadFailed")}</p>
					<Button onClick={() => void query.refetch()}>{t("retry")}</Button>
				</div>
			) : null}
			{query.data && profiles.length === 0 ? (
				<div className="seller-card space-y-4">
					<p className="m-0">{t("list.empty")}</p>
					<Button href={`${BASE}/new`}>{t("list.createFirst")}</Button>
				</div>
			) : null}
			{profiles.length > 0 ? (
				<>
					<ul className="m-0 flex list-none flex-col gap-3 p-0">
						{profiles.map((profile) => (
							<li key={profile.profileId} className="seller-card space-y-1">
								<div className="flex items-center justify-between gap-3">
									<strong>
										{profile.name}
										{profile.isDefault ? (
											<span className="ml-2 text-sm">
												{t("list.defaultBadge")}
											</span>
										) : null}
									</strong>
									<Link href={`${BASE}/${profile.profileId}`}>
										{t("list.edit")}
									</Link>
								</div>
								<p className="m-0 text-sm">
									{t("list.zoneCount", { count: profile.zones.length })}
									{" · "}
									{profileSummary(profile, t("list.separator"))}
								</p>
								{!profile.isDefault && profile.productCount > 0 ? (
									<p className="m-0 text-sm">
										{t("list.productCount", { count: profile.productCount })}
									</p>
								) : null}
							</li>
						))}
					</ul>
					<div>
						<Button href={`${BASE}/new`} variant="bordered" color="default">
							{t("list.add")}
						</Button>
					</div>
				</>
			) : null}
		</SellerPageShell>
	);
}
