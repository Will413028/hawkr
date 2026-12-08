"use client";

import { useTranslations } from "next-intl";
import Link from "@/components/shared/Link";
import WarningNotice from "@/components/shared/WarningNotice";
import { useAuth } from "@/lib/auth/context";
import {
	suspensionCategoryText,
	suspensionReasonText,
} from "@/lib/auth/suspension";
import { useUiText } from "@/lib/i18n/ui-text";

export default function AccountSuspensionBanner() {
	const ut = useUiText();
	const t = useTranslations("account.suspension");
	const auth = useAuth();
	if (auth.status !== "signedIn") return null;
	const suspension = auth.identity.suspension;
	if (!suspension) return null;
	const category = suspensionCategoryText(ut, suspension);
	const reason = suspensionReasonText(suspension);
	return (
		<div className="px-4 pt-2">
			<WarningNotice>
				<span>{t("bannerTitle")}</span>
				{category ? <span>{category}</span> : null}
				{reason ? <span>{reason}</span> : null}
				<Link href="/account/settings" className="font-bold underline">
					{t("bannerLink")}
				</Link>
			</WarningNotice>
		</div>
	);
}
