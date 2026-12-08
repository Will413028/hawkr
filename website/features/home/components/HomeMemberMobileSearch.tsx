"use client";

import HomeCompactSearch from "@/features/home/components/HomeCompactSearch";
import { useAuth } from "@/lib/auth/context";

export default function HomeMemberMobileSearch() {
	const { status } = useAuth();

	if (status !== "signedIn") return null;

	return (
		<section
			className="home-fixed-section relative z-[3] hidden [@media(max-width:840px)]:block"
			aria-label="商品搜尋"
			data-home-member-search
		>
			<HomeCompactSearch className="w-full" recoveryScope="member-mobile" />
		</section>
	);
}
