"use client";

import * as React from "react";
import { createDelegatedRepos } from "@/lib/seller-data/delegated-repos";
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
	const bundle = React.useMemo(() => createDelegatedRepos(storeId), [storeId]);

	const identity = React.useMemo<DelegatedIdentity>(
		() =>
			summary
				? delegatedIdentityOf(summary)
				: { adminId: "", storeId, issuedAt: "", revision: 0 },
		[storeId, summary],
	);

	const scope = React.useMemo(
		() =>
			createDelegatedScope({
				storeId,
				sessionId,
				bundle,
				identity,
				summary,
				capabilities,
			}),
		[bundle, capabilities, identity, sessionId, storeId, summary],
	);

	return (
		<SellerDataScopeProvider scope={scope}>{children}</SellerDataScopeProvider>
	);
}
