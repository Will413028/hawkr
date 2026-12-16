import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ suggest: vi.fn(), trending: vi.fn() }));
vi.mock("@/lib/catalog/public", () => ({
	suggestHashtags: mocks.suggest,
	trendingHashtags: mocks.trending,
}));

const { searchHashtags } = await import("./SearchHashtagNav");

beforeEach(() => {
	vi.resetAllMocks();
	mocks.suggest.mockResolvedValue([]);
	mocks.trending.mockResolvedValue([]);
});

describe("searchHashtags", () => {
	it("matches product hashtags containing the keyword without its leading #", async () => {
		await searchHashtags("  ##芒果 ");
		expect(mocks.suggest).toHaveBeenCalledWith("芒果", {
			contains: true,
			maxResults: 10,
		});
		expect(mocks.trending).not.toHaveBeenCalled();
	});

	it("shows trending hashtags when there is no keyword", async () => {
		await searchHashtags(" # ");
		expect(mocks.trending).toHaveBeenCalledWith(10);
		expect(mocks.suggest).not.toHaveBeenCalled();
	});
});
