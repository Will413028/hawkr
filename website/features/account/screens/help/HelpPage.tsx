import Link from "@/components/shared/Link";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { helpFaqFor, helpText } from "@/lib/content/help";
import type { AppLocale } from "@/lib/intl/locales";

export default function HelpPage({ locale }: { locale: AppLocale }) {
	const text = helpText[locale].help;
	const faqs = helpFaqFor(locale);

	return (
		<div className="help-page">
			<SellerPageShell title={text.title} subtitle={text.subtitle}>
				<section className="seller-card">
					<header className="seller-card__head">
						<h2>{text.faqHeading}</h2>
					</header>
					<ul className="list-none m-0 p-0 flex flex-col gap-2">
						{faqs.map((item) => (
							<li key={item.id}>
								<details className="group bg-content2 rounded-hkui-md p-[12px_16px]">
									<summary className="list-none [&::-webkit-details-marker]:hidden font-semibold cursor-pointer py-1 select-none flex items-center before:content-['›'] before:inline-block before:mr-2 before:transition-transform before:duration-200 group-open:before:rotate-90">
										{item.q}
									</summary>
									<p className="mt-2 text-sm text-foreground-muted leading-relaxed">
										{item.a}
									</p>
								</details>
							</li>
						))}
					</ul>
				</section>

				<section className="seller-card">
					<header className="seller-card__head">
						<h2>{text.contactHeading}</h2>
					</header>
					<ul className="list-none m-0 p-0 flex flex-col gap-2">
						<li>
							<Link
								href="/contact"
								className="flex flex-col gap-0.5 p-3 px-4 bg-hk-surface-muted rounded-hk-md text-inherit no-underline transition-colors duration-200 ease-in-out hover:bg-hk-surface-panel"
							>
								<strong className="text-sm font-semibold text-hk-heading">
									{text.supportTitle}
								</strong>
								<small className="text-xs text-foreground-soft">
									{text.supportDetail}
								</small>
							</Link>
						</li>
					</ul>
				</section>

				<section className="seller-card">
					<header className="seller-card__head">
						<h2>{text.policyHeading}</h2>
					</header>
					<ul className="list-none m-0 p-0 flex flex-col gap-2">
						<li>
							<Link
								href="/return-policy"
								className="flex flex-col gap-0.5 p-3 px-4 bg-hk-surface-muted rounded-hk-md text-inherit no-underline transition-colors duration-200 ease-in-out hover:bg-hk-surface-panel"
							>
								<strong className="text-sm font-semibold text-hk-heading">
									{text.returnPolicyTitle}
								</strong>
								<small className="text-xs text-foreground-soft">
									{text.returnPolicyDetail}
								</small>
							</Link>
						</li>
						<li>
							<Link
								href="/terms"
								className="flex flex-col gap-0.5 p-3 px-4 bg-hk-surface-muted rounded-hk-md text-inherit no-underline transition-colors duration-200 ease-in-out hover:bg-hk-surface-panel"
							>
								<strong className="text-sm font-semibold text-hk-heading">
									{text.termsTitle}
								</strong>
								<small className="text-xs text-foreground-soft" />
							</Link>
						</li>
						<li>
							<Link
								href="/privacy"
								className="flex flex-col gap-0.5 p-3 px-4 bg-hk-surface-muted rounded-hk-md text-inherit no-underline transition-colors duration-200 ease-in-out hover:bg-hk-surface-panel"
							>
								<strong className="text-sm font-semibold text-hk-heading">
									{text.privacyTitle}
								</strong>
								<small className="text-xs text-foreground-soft" />
							</Link>
						</li>
					</ul>
				</section>
			</SellerPageShell>
		</div>
	);
}
