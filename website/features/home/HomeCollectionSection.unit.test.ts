import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import HomeCollectionSection from "@/features/home/components/HomeCollectionSection";
import {
	type HomeCollectionBlock,
	homeCollectionPageFingerprint,
} from "@/lib/discovery/home-blocks";
import { queryKeys } from "@/lib/query/keys";

const captureProps = vi.hoisted(() => vi.fn());

vi.mock("@/features/home/components/HomeCompactNewArrivals", () => ({
	default: (props: { hasMore: boolean }) => {
		captureProps(props);
		return null;
	},
}));

describe("HomeCollectionSection", () => {
	beforeEach(() => {
		captureProps.mockClear();
	});

	it("hides load more when the last fetched page has no next token", () => {
		const block: HomeCollectionBlock = {
			kind: "COLLECTION",
			position: 1,
			collectionId: "collection-1",
			title: "Collection",
			intro: "",
			products: [],
			nextPageToken: "next-1",
		};
		const initialPage = {
			products: block.products,
			nextPageToken: block.nextPageToken,
		};
		const fingerprint = homeCollectionPageFingerprint(initialPage);
		const client = new QueryClient({
			defaultOptions: { queries: { retry: false } },
		});
		client.setQueryData(
			queryKeys.home.collection("en", block.collectionId, fingerprint),
			{ pages: [{ products: [], nextPageToken: "" }], pageParams: [""] },
		);

		renderToString(
			createElement(
				QueryClientProvider,
				{ client },
				createElement(HomeCollectionSection, {
					block,
					locale: "en",
					seedFirstPage: true,
				}),
			),
		);

		expect(captureProps).toHaveBeenCalledWith(
			expect.objectContaining({ hasMore: false }),
		);
		client.clear();
	});
});
