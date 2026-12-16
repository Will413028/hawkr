import Link from "@/components/shared/Link";

export default function DelegatedAreaUnauthorized({
	reason,
	backHref,
	backLabel,
}: {
	reason: string;
	backHref?: string;
	backLabel?: string;
}) {
	return (
		<section className="adm-panel">
			<h1 className="adm-panel__title">不在本次代行授權範圍</h1>
			<p className="adm-panel__hint">{reason}</p>
			{backHref ? (
				<Link href={backHref} data-hkui-button="" className="adm-blocked__link">
					{backLabel ?? "返回"}
				</Link>
			) : null}
		</section>
	);
}
