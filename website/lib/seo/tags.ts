export function productTag(id: string | number): string {
	return `product:${id}`;
}

export function sellerTag(id: string | number): string {
	return `seller:${id}`;
}

export const PUBLIC_CACHE_TAGS = {
	products: "products:list",
	posts: "posts:list",
	sellers: "sellers:list",
	hashtags: "hashtags:list",
	categories: "categories",
} as const;
