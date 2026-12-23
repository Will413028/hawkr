import { createTranslator } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import { messagesFor } from "@/lib/intl/config";
import type { AppLocale } from "@/lib/intl/locales";

export default function HowItWorksDemoSection({
	locale,
}: {
	locale: AppLocale;
}) {
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "content.howItWorks",
	});
	return (
		<section className="demo" id="how-it-works-demo">
			<header className="sect-head sect-head--center">
				<div>
					<div className="eyebrow">
						<span className="eb-dot" />
						{t("eyebrow")}
					</div>
					<h2>
						{t("headingLead")}
						<br />
						{t("headingMiddle")}
						<em>{t("headingAccent")}</em>
					</h2>
					<p>{t("intro")}</p>
				</div>
			</header>
			<div className="demo-grid">
				<article className="demo-step">
					<div className="phone phone--bare phone--tilt-l">
						<AppImage
							className="phone-screen"
							src="/placeholders/phone-screen.svg"
							alt={t("searchAlt")}
							width={520}
							height={1080}
							loading="eager"
							fetchPriority="low"
							sizes="(max-width: 760px) 280px, 320px"
							style={{ width: "100%", height: "auto" }}
						/>
						<span className="phone-tag pt-1">
							<AppIcon
								name="sparkle"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("searchTagBrowse")}
						</span>
						<span className="phone-tag pt-2">
							<AppIcon
								name="bolt"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("searchTagFast")}
						</span>
					</div>
					<div className="step-meta">
						<div className="step-num">01</div>
						<h3>{t("searchTitle")}</h3>
						<p>{t("searchBody")}</p>
					</div>
				</article>

				<article className="demo-step">
					<div className="phone phone--bare phone--tilt-r">
						<AppImage
							className="phone-screen"
							src="/placeholders/phone-screen.svg"
							alt={t("productAlt")}
							width={520}
							height={1080}
							loading="eager"
							fetchPriority="low"
							sizes="(max-width: 760px) 280px, 320px"
							style={{ width: "100%", height: "auto" }}
						/>
						<span className="phone-tag pt-1">
							<AppIcon
								name="location"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("productTagInfo")}
						</span>
						<span className="phone-tag pt-2">
							<AppIcon
								name="user"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("productTagShop")}
						</span>
					</div>
					<div className="step-meta">
						<div className="step-num">02</div>
						<h3>{t("productTitle")}</h3>
						<p>{t("productBody")}</p>
					</div>
				</article>

				<article className="demo-step">
					<div className="phone phone--bare phone--tilt-l">
						<AppImage
							className="phone-screen"
							src="/placeholders/phone-screen.svg"
							alt={t("orderAlt")}
							width={520}
							height={1080}
							loading="eager"
							fetchPriority="low"
							sizes="(max-width: 760px) 280px, 320px"
							style={{ width: "100%", height: "auto" }}
						/>
						<span className="phone-tag pt-1">
							<AppIcon
								name="clipboard"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("orderTagClear")}
						</span>
						<span className="phone-tag pt-2">
							<AppIcon
								name="shield"
								size={14}
								className="inline-block mr-1 align-[-0.15em]"
							/>
							{t("orderTagSupport")}
						</span>
					</div>
					<div className="step-meta">
						<div className="step-num">03</div>
						<h3>{t("orderTitle")}</h3>
						<p>{t("orderBody")}</p>
					</div>
				</article>
			</div>
		</section>
	);
}
