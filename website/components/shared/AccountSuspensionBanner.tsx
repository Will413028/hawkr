"use client";

import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import WarningNotice from "@/components/shared/WarningNotice";
import { useAuth } from "@/lib/auth/context";
import type { IdentityEnforcement } from "@/lib/auth/storage";
import {
	suspensionCategoryText,
	suspensionReasonText,
} from "@/lib/auth/suspension";
import { useUiText } from "@/lib/i18n/ui-text";

function EnforcementBanner({
	title,
	state,
}: {
	title: string;
	state: IdentityEnforcement;
}) {
	const ut = useUiText();
	const t = useTranslations("account.suspension");
	const category = suspensionCategoryText(ut, state);
	const reason = suspensionReasonText(state);
	return (
		<div className="px-4 pt-2">
			<WarningNotice>
				<span>{title}</span>
				{category ? <span>{category}</span> : null}
				{reason ? <span>{reason}</span> : null}
				<Link href="/account/enforcements" className="font-bold underline">
					{t("bannerLink")}
				</Link>
			</WarningNotice>
		</div>
	);
}

export default function AccountSuspensionBanner() {
	const t = useTranslations("account");
	const auth = useAuth();
	if (auth.status !== "signedIn") return null;
	const { suspension, restriction } = auth.identity;
	return (
		<>
			{suspension ? (
				<EnforcementBanner
					title={t("suspension.bannerTitle")}
					state={suspension}
				/>
			) : null}
			{restriction ? (
				<EnforcementBanner
					title={t("restriction.bannerTitle")}
					state={restriction}
				/>
			) : null}
		</>
	);
}
