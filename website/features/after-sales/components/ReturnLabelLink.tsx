import { useTranslations } from "next-intl";

export function ReturnLabelLink({ url }: { url: string }) {
	const t = useTranslations("afterSales");
	return (
		<a
			href={url}
			download
			className="inline-flex min-h-11 items-center self-start text-sm font-semibold text-hkui-primary hover:underline"
		>
			{t("downloadReturnLabel")}
		</a>
	);
}
