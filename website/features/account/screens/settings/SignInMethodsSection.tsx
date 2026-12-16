"use client";

import { useQuery } from "@tanstack/react-query";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { buttonClasses } from "@/components/ui/Button";
import { fetchLinkedProviders, type LoginProvider } from "@/lib/api/auth";
import { accountQueryFn } from "@/lib/auth/account-query";
import { linkErrorKey, linkStartUrl } from "@/lib/auth/oauth-start";
import { useAccountStatus } from "@/lib/auth/use-account-status";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { localizeHref } from "@/lib/intl/navigation";
import { useRoutedLocale } from "@/lib/intl/routed-locale";
import { queryKeys } from "@/lib/query/keys";
import { DISPLAY_ROW } from "./settings-row";

export const SETTINGS_PATH = "/account/settings";

const PROVIDERS: readonly { provider: LoginProvider; name: string }[] = [
	{ provider: "google", name: "Google" },
	{ provider: "line", name: "LINE" },
];

export default function SignInMethodsSection() {
	const t = useTranslations("account.signInMethods");
	const tCommon = useTranslations("common");
	const tAuthError = useTranslations("auth.error");
	const tLinkError = useTranslations("auth.linkError");
	const locale = useRoutedLocale();
	const status = useAccountStatus();
	const identity = useQueryIdentity();
	const searchParams = useSearchParams();
	const query = useQuery({
		queryKey: queryKeys.buyer.linkedProviders(identity),
		queryFn: accountQueryFn(status, fetchLinkedProviders),
	});

	const linkError = linkErrorKey(searchParams?.get("link_error"));
	const errorText = !linkError
		? null
		: linkError.ns === "auth.error"
			? tAuthError(linkError.key)
			: tLinkError(linkError.key);
	const returnTo = localizeHref(SETTINGS_PATH, locale);
	const linked = new Set(query.data ?? []);

	return (
		<div className="mt-4 flex flex-col gap-2">
			<h3 className="m-0 text-sm font-semibold text-hk-heading">
				{t("title")}
			</h3>
			{errorText ? (
				<p
					className="my-[var(--hkui-space-3)] p-[var(--hkui-space-3)_var(--hkui-space-4)] rounded-[var(--hkui-radius-md)] bg-[var(--hkui-danger-50)] text-[var(--hkui-danger-700)] text-[length:var(--hkui-text-small)]"
					role="alert"
				>
					{errorText}
				</p>
			) : null}
			<ul className="list-none m-0 p-0 flex flex-col gap-2">
				{PROVIDERS.map(({ provider, name }) => (
					<li key={provider} className={DISPLAY_ROW}>
						<strong className="text-sm font-semibold text-hk-heading">
							{name}
						</strong>
						{query.isPending ? (
							<small className="text-xs text-foreground-soft">
								{tCommon("loading")}
							</small>
						) : query.isError ? (
							<small className="text-xs text-foreground-soft" role="alert">
								{tCommon("error")}
							</small>
						) : linked.has(provider) ? (
							<small className="text-xs text-foreground-soft">
								{t("linked")}
							</small>
						) : (
							<a
								href={linkStartUrl(provider, returnTo)}
								className={buttonClasses({ variant: "bordered", size: "sm" })}
							>
								{t("link")}
							</a>
						)}
					</li>
				))}
			</ul>
		</div>
	);
}
