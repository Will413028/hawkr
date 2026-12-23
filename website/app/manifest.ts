import type { MetadataRoute } from "next";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

export default function manifest(): MetadataRoute.Manifest {
	const brand = messagesFor(defaultLocale).content.brand;
	return {
		name: brand.title,
		short_name: "Hawkr",
		description: brand.description,
		start_url: "/",
		display: "standalone",
		background_color: "#fffdf7",
		theme_color: "#b8441f",
		icons: [
			{ src: "/brand/logo-mark.svg", sizes: "any", type: "image/svg+xml" },
		],
	};
}
