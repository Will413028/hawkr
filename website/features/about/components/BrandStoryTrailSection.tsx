import { createTranslator } from "next-intl";
import BrandLogo from "@/components/shared/BrandLogo";
import { messagesFor } from "@/lib/intl/config";
import type { AppLocale } from "@/lib/intl/locales";

export default function BrandStoryTrailSection({
	locale,
}: {
	locale: AppLocale;
}) {
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "content.brandStory",
	});
	return (
		<section className="story-trail">
			<header className="trail-head">
				<div className="eyebrow">
					<span className="eb-dot" />
					{t("eyebrow")}
				</div>
				<h2>
					{t("headingLead")} <em>Hawkr</em> {t("headingTail")}
				</h2>
			</header>
			<div className="story-trail-inner">
				<svg
					className="story-trail-path"
					viewBox="0 0 1180 1100"
					preserveAspectRatio="none"
					aria-hidden="true"
				>
					<path d="M 230 200 C 360 320, 900 320, 950 540 C 1000 760, 380 780, 280 920" />
				</svg>

				<article className="trail-stop">
					<div className="trail-illus-wrap">
						<div className="trail-illus trail-illus--field" />
						<span
							className="trail-mascot trail-mascot--field trail-mascot--portrait"
							aria-hidden="true"
						>
							<BrandLogo variant="mark" size="fill" />
						</span>
					</div>
					<div className="trail-copy">
						<h3>
							{t("verifiedLead")} <em>{t("verifiedAccent")}</em>
						</h3>
						<p>{t("verifiedBody")}</p>
					</div>
				</article>

				<article className="trail-stop">
					<div className="trail-illus-wrap">
						<div className="trail-illus trail-illus--orchard" />
						<span
							className="trail-mascot trail-mascot--orchard trail-mascot--portrait"
							aria-hidden="true"
						>
							<BrandLogo variant="mark" size="fill" />
						</span>
					</div>
					<div className="trail-copy">
						<h3>
							{t("protectedLead")} <em>{t("protectedAccent")}</em>
						</h3>
						<p>{t("protection")}</p>
					</div>
				</article>

				<article className="trail-stop">
					<div className="trail-illus-wrap">
						<div className="trail-illus trail-illus--wheat" />
						<span
							className="trail-mascot trail-mascot--wheat trail-mascot--portrait"
							aria-hidden="true"
						>
							<BrandLogo variant="mark" size="fill" />
						</span>
					</div>
					<div className="trail-copy">
						<h3>
							{t("findLead")} <em>{t("findAccent")}</em>
						</h3>
						<p>{t("findBody")}</p>
					</div>
				</article>
			</div>
		</section>
	);
}
