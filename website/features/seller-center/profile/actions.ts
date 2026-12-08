"use server";

import { createClient } from "@connectrpc/connect";
import { IdentityAppService } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { revalidateTag } from "next/cache";
import { sessionCookieHeader } from "@/lib/auth/session-cookie.server";
import { authedTransport } from "@/lib/connect/transport";
import { defaultLocale } from "@/lib/intl/locales";
import { sellerTag } from "@/lib/seo/tags";

function validSellerCacheId(value: string | undefined): value is string {
	return Boolean(value && /^\d{1,20}$/.test(value));
}

async function hasLiveSession(): Promise<boolean> {
	const cookie = await sessionCookieHeader();
	if (!cookie) return false;
	try {
		const res = await createClient(
			IdentityAppService,
			authedTransport({ locale: defaultLocale, cookie }),
		).getSession({});
		return Boolean(res.account?.id);
	} catch {
		return false;
	}
}

export async function revalidateOwnSellerProfile(input: {
	accountId?: string;
	storeCode?: string;
}): Promise<void> {
	if (!(await hasLiveSession())) {
		throw new Error("登入狀態已失效，無法更新公開商店頁");
	}

	const ids = new Set(
		[input.accountId, input.storeCode].filter(validSellerCacheId),
	);
	if (ids.size === 0) {
		throw new Error("缺少可更新的商店識別碼");
	}

	for (const id of ids) {
		revalidateTag(sellerTag(id), { expire: 0 });
	}
}
