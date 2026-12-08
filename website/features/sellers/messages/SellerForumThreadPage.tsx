import { Code, ConnectError } from "@connectrpc/connect";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import SellerMessageTab from "@/features/sellers/components/SellerMessageTab";
import { getCachedStore } from "@/lib/api/cached";
import { getEnv } from "@/lib/config/env";
import { fetchSellerForumThread } from "@/lib/forum/repo";
import { canonicalThreadId } from "@/lib/forum/thread-id";
import { resolveStorefront } from "@/lib/seller/storefront-seller";
import { localeFromParam } from "@/lib/seo/metadata";
import { sellerCanonicalUrl } from "@/lib/seo/urls";
import { sellerMessagesText } from "./text";

interface Props {
	params: Promise<{ locale: string; id: string; threadId: string }>;
}

const FORUM_PAGE_SIZE = 20;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
	const { id, locale } = await params;
	const seller = await getCachedStore(id);
	const text = sellerMessagesText(locale);
	if (!seller) return { title: text.notFound() };
	const canonical = sellerCanonicalUrl(
		seller,
		id,
		localeFromParam(locale),
		"/messages",
	);
	return {
		title: text.title(seller.name),
		alternates: { canonical },
		robots: { index: false },
	};
}

export default async function ForumThreadPage({ params }: Props) {
	const { id, threadId: rawThreadId, locale } = await params;
	const threadId = canonicalThreadId(rawThreadId);
	if (!threadId) notFound();
	const storeId = (await resolveStorefront(id))?.storeId ?? "";
	const thread = storeId
		? await fetchSellerForumThread(storeId, threadId, {
				pageSize: FORUM_PAGE_SIZE,
				locale: localeFromParam(locale),
				signal: AbortSignal.timeout(getEnv().apiTimeoutMs),
			}).catch((e: unknown) => {
				if (ConnectError.from(e).code === Code.NotFound) notFound();
				return undefined;
			})
		: undefined;

	return (
		<section
			className="max-w-[720px] mx-auto py-[var(--hkui-space-6,24px)] px-[var(--hkui-space-5,20px)] pb-[var(--hkui-space-12,48px)]"
			data-hk-page-content-ready="seller-storefront"
		>
			<SellerMessageTab
				sellerId={storeId}
				routeId={id}
				threadId={threadId}
				initialData={thread?.top}
				initialReplies={thread?.replies}
			/>
		</section>
	);
}
