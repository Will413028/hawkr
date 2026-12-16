"use client";

import { FOOTER_TEXT_LINK } from "@/components/shared/footerChrome";
import Link from "@/components/shared/Link";
import { useAuth } from "@/lib/auth/context";

export default function FooterLoginLink({
	className = FOOTER_TEXT_LINK,
}: {
	className?: string;
}) {
	const { status } = useAuth();
	if (status === "unknown" || status === "signedIn") return null;
	return (
		<li>
			<Link href="/login" hardNavigation className={className}>
				登入
			</Link>
		</li>
	);
}
