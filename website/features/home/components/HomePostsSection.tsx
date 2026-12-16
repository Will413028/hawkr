import { connection } from "next/server";
import HomeCompactMarketStage from "@/features/home/components/HomeCompactMarketStage";
import { getCachedPublicPosts } from "@/lib/api/cached";
import { HOME_SECTION_TIMEOUT_MS } from "@/lib/api/home-bootstrap.server";
import {
	type HomePostsBlock,
	loadHomeSectionOrHide,
} from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";

export default async function HomePostsSection({
	block,
	locale,
}: {
	block: HomePostsBlock;
	locale: AppLocale;
}) {
	await connection();
	const posts = await loadHomeSectionOrHide(
		async () =>
			(await getCachedPublicPosts(8, locale, HOME_SECTION_TIMEOUT_MS)).records,
	);
	if (!posts) return null;
	return (
		<HomeCompactMarketStage
			posts={posts}
			products={[]}
			title={block.title}
			intro={block.intro}
			showProducts={false}
		/>
	);
}
