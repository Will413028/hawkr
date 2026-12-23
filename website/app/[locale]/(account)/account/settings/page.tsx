import SettingsPage, {
	metadata,
} from "@/features/account/screens/settings/SettingsPage";
import { localeFromParam } from "@/lib/seo/metadata";

export { metadata };

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	return <SettingsPage locale={localeFromParam((await params).locale)} />;
}
