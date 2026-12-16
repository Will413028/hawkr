import "server-only";

import { cacheTag } from "next/cache";
import { connection } from "next/server";
import { applyCacheTier, timedFetch } from "@/lib/api/cached";
import { getEnv } from "@/lib/config/env";
import { discoveryPublicClient } from "@/lib/connect/discovery";
import {
	type HomeBlocksResponse,
	homeBlocksResponseFromRpc,
} from "@/lib/discovery/home-blocks";
import type { AppLocale } from "@/lib/intl/locales";
import { PUBLIC_CACHE_TAGS } from "@/lib/seo/tags";

export const HOME_SECTION_TIMEOUT_MS = 4_000;

function homeSectionSignal(): AbortSignal {
	return AbortSignal.timeout(
		Math.min(HOME_SECTION_TIMEOUT_MS, getEnv().apiTimeoutMs),
	);
}

async function readCachedHomeBlocks(
	locale: AppLocale,
): Promise<HomeBlocksResponse> {
	"use cache";
	cacheTag(
		PUBLIC_CACHE_TAGS.products,
		PUBLIC_CACHE_TAGS.sellers,
		PUBLIC_CACHE_TAGS.posts,
		PUBLIC_CACHE_TAGS.categories,
	);
	applyCacheTier("COMMERCE_LIVE");
	return timedFetch(
		"home-blocks",
		async () => {
			const response = homeBlocksResponseFromRpc(
				await discoveryPublicClient({ locale }).listHomeBlocks(
					{},
					{ signal: homeSectionSignal() },
				),
			);
			if (response.partial) {
				throw new Error();
			}
			return response;
		},
		{
			key: ["home-blocks", locale],
			endpoint: "DiscoveryPublicService/ListHomeBlocks",
		},
	);
}

async function readFreshHomeBlocks(
	locale: AppLocale,
): Promise<HomeBlocksResponse> {
	const response = await discoveryPublicClient({ locale }).listHomeBlocks(
		{},
		{ signal: homeSectionSignal() },
	);
	return homeBlocksResponseFromRpc(response);
}

export async function readHomeBlocks(
	locale: AppLocale,
): Promise<HomeBlocksResponse> {
	await connection();
	try {
		return await readCachedHomeBlocks(locale);
	} catch {
		return readFreshHomeBlocks(locale);
	}
}
