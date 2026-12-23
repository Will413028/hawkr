import { createTranslator } from "next-intl";
import AppImage from "@/components/shared/AppImage";
import BrandLogo from "@/components/shared/BrandLogo";
import { messagesFor } from "@/lib/intl/config";
import { headingTags } from "@/lib/intl/heading-tags";
import type { AppLocale } from "@/lib/intl/locales";
import SellerSpotlightCard from "./SellerSpotlightCard";

const PARTNER_TYPES = [
	{ index: "01", key: "brand", scene: "/placeholders/scene-irrigation.svg" },
	{ index: "02", key: "store", scene: "/placeholders/scene-market.svg" },
	{ index: "03", key: "maker", scene: "/placeholders/scene-greenhouse.svg" },
] as const;

export default function SellerPartnerExpansion({
	locale,
}: {
	locale: AppLocale;
}) {
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "content.partners",
	});
	return (
		<section
			className="seller-fit seller-snap-section"
			aria-labelledby="seller-fit-title"
			data-seller-snap
		>
			<header className="sect-head sect-head--center seller-fit__head">
				<div>
					<div className="eyebrow eyebrow--hashtags">
						<span>{t("tagFit")}</span>
						<span>{t("tagList")}</span>
					</div>
					<h2 id="seller-fit-title">{t.rich("heading", headingTags)}</h2>
					<p>{t("intro")}</p>
				</div>
			</header>

			<div className="seller-fit__grid">
				{PARTNER_TYPES.map((partner) => (
					<SellerSpotlightCard className="seller-fit-card" key={partner.key}>
						<div className="seller-fit-card__art" aria-hidden="true">
							<AppImage
								className="seller-fit-card__scene"
								src={partner.scene}
								alt=""
								fill
								sizes="(max-width: 720px) 100vw, 33vw"
							/>
							<span className="seller-fit-card__mascot">
								<BrandLogo variant="mark" size="fill" />
							</span>
						</div>
						<div className="seller-fit-card__copy">
							<div className="seller-fit-card__meta">
								<span>{partner.index}</span>
								{t(`${partner.key}Label`)}
							</div>
							<h3>{t(`${partner.key}Title`)}</h3>
							<p>{t(`${partner.key}Body`)}</p>
						</div>
					</SellerSpotlightCard>
				))}
			</div>
		</section>
	);
}
