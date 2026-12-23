import { createTranslator } from "next-intl";
import AnchorLink from "@/components/shared/AnchorLink";
import Link from "@/components/shared/Link";
import { messagesFor } from "@/lib/intl/config";
import "@/styles/features/home.css";
import "@/styles/features/about.css";
import HomeProcessCards from "@/features/home/components/HomeProcessCards";
import { openhuninn } from "@/lib/fonts/openhuninn";
import { zenMaruGothic } from "@/lib/fonts/zenMaruGothic";
import type { AppLocale } from "@/lib/intl/locales";
import AboutHeroMascot from "./components/AboutHeroMascot";
import BrandStoryTrailSection from "./components/BrandStoryTrailSection";
import HowItWorksDemoSection from "./components/HowItWorksDemoSection";

export default function AboutPage({ locale }: { locale: AppLocale }) {
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "content.about",
	});
	return (
		<div
			className={`hkh-page ${zenMaruGothic.variable} ${openhuninn.variable}`}
		>
			<section className="hero about-hero">
				<div className="hero-grid about-hero-grid">
					<div className="about-hero-content">
						<div className="hero-copy about-hero-heading">
							<div className="eyebrow">
								<span className="eb-dot" />
								{t("eyebrow")}
							</div>
							<h1 className="max-w-[14ch]">
								{t("headingLead")}
								<br />
								<em>{t("headingAccent")}</em>
							</h1>
						</div>

						<div className="hero-copy about-hero-body">
							<p className="lede">{t("lede")}</p>

							<div className="hero-ctas">
								<Link className="btn btn-primary" href="/market/products">
									{t("shop")}
								</Link>
								<AnchorLink className="btn btn-ghost" href="#how-it-works-demo">
									{t("how")}
								</AnchorLink>
							</div>

							<ul className="hero-trust">
								<li>
									<i aria-hidden="true" />
									{t("trustDirect")}
								</li>
								<li>
									<i aria-hidden="true" />
									{t("trustPayment")}
								</li>
								<li>
									<i aria-hidden="true" />
									{t("trustStory")}
								</li>
							</ul>
						</div>
					</div>

					<AboutHeroMascot />
				</div>
			</section>

			<HomeProcessCards />
			<HowItWorksDemoSection locale={locale} />
			<BrandStoryTrailSection locale={locale} />
		</div>
	);
}
