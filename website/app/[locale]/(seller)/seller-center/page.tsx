import { redirect } from "@/lib/intl/navigation";
import { localeFromParam } from "@/lib/seo/metadata";

export const metadata = { title: "賣家中心" };

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	redirect({
		href: "/seller-center/dashboard",
		locale: localeFromParam((await params).locale),
	});
}
