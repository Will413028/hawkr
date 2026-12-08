import type { MetadataRoute } from "next";
import { CANARY_PATH } from "@/lib/canary/sentinel";
import { getEnv } from "@/lib/config/env";
import { siteUrl } from "@/lib/seo/urls";

export function buildRobots(indexable: boolean): MetadataRoute.Robots {
	if (!indexable) {
		return { rules: { userAgent: "*", disallow: "/" } };
	}
	return {
		rules: {
			userAgent: "*",
			allow: "/",
			disallow: ["/api/", "/adm", CANARY_PATH],
		},
		sitemap: `${siteUrl()}/sitemap.xml`,
		host: siteUrl(),
	};
}

export default function robots(): MetadataRoute.Robots {
	return buildRobots(getEnv().seoIndexable);
}
