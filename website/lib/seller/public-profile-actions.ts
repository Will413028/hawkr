"use server";

import { createClient } from "@connectrpc/connect";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { revalidateTag } from "next/cache";
import { headers } from "next/headers";
import { isDelegatedSessionId } from "@/lib/api/delegated-session-id";
import { readAdminIdentity } from "@/lib/auth/admin-identity.server";
import { sessionCookieHeader } from "@/lib/auth/session-cookie.server";
import { servesWorkspace } from "@/lib/config/workspace-host";
import { authedTransport, publicTransport } from "@/lib/connect/transport";
import { CodedError } from "@/lib/errors/coded";
import { defaultLocale } from "@/lib/intl/locales";
import { sellerTag } from "@/lib/seo/tags";

function validSellerCacheId(value: string): boolean {
	return /^\d{1,20}$/.test(value);
}

async function ownStoreIds(): Promise<string[] | null> {
	const cookie = await sessionCookieHeader();
	if (!cookie) return null;
	try {
		const { store } = await createClient(
			SellerAppService,
			authedTransport({ locale: defaultLocale, cookie }),
		).getMyStore({});
		return store ? [store.id, store.storeCode] : null;
	} catch {
		return null;
	}
}

async function delegatedStoreIds(sessionId: string): Promise<string[] | null> {
	const incoming = await headers();
	if (!servesWorkspace(incoming.get("host"))) return null;
	const identityToken = readAdminIdentity(incoming);
	if (!identityToken || !isDelegatedSessionId(sessionId)) return null;
	try {
		const { session } = await createClient(
			DelegationAdminService,
			publicTransport({ locale: defaultLocale, noStore: true }),
		).getSession(
			{ sessionId },
			{ headers: { Authorization: `Bearer ${identityToken}` } },
		);
		if (session?.status !== DelegationStatus.ACTIVE) return null;
		return session.target ? [session.target.storeId] : null;
	} catch {
		return null;
	}
}

export async function revalidateOwnSellerProfile(
	delegationSessionId?: string,
): Promise<void> {
	const candidates =
		delegationSessionId === undefined
			? await ownStoreIds()
			: await delegatedStoreIds(delegationSessionId);
	if (!candidates) {
		throw new CodedError("seller.signedOutPublicPage");
	}

	const ids = new Set(candidates.filter(validSellerCacheId));
	if (ids.size === 0) {
		throw new Error("no store identifier to revalidate");
	}

	for (const id of ids) {
		revalidateTag(sellerTag(id), { expire: 0 });
	}
}
