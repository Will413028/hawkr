"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { SellerDataScopeProvider } from "@/lib/seller-data/scope";
import { useDelegatedSession } from "./DelegatedSessionContext";
import { createDelegatedScope } from "./delegated-scope";
import { type DelegatedIdentity, delegatedIdentityOf } from "./session";

export default function DelegatedSellerDataProvider({
	storeId,
	children,
}: {
	storeId: string;
	children: React.ReactNode;
}) {
	const { summary, capabilities, sessionId } = useDelegatedSession();
	const actingNotice = useTranslations("orderCancel")("delegatedActor");

	const identity = React.useMemo<DelegatedIdentity>(
		() =>
			summary
				? delegatedIdentityOf(summary)
				: { sessionId, adminId: "", storeId, issuedAt: "", revision: 0 },
		[sessionId, storeId, summary],
	);

	const scope = React.useMemo(
		() =>
			createDelegatedScope({
				storeId,
				sessionId,
				identity,
				summary,
				capabilities,
				actingNotice,
			}),
		[actingNotice, capabilities, identity, sessionId, storeId, summary],
	);

	return (
		<SellerDataScopeProvider scope={scope}>{children}</SellerDataScopeProvider>
	);
}
