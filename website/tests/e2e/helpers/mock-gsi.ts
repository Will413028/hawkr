import type { Page } from "@playwright/test";

declare global {
	interface Window {
		__gsiCb?: (response: { credential: string }) => void;

		__gsiNonces?: (string | undefined)[];
	}
}

export async function installProviderMocks(
	page: Page,
	idToken = "test-id-token",
) {
	await page.addInitScript((tok) => {
		window.google = {
			accounts: {
				id: {
					initialize(cfg: {
						callback: (r: { credential: string }) => void;
						nonce?: string;
					}) {
						window.__gsiCb = cfg.callback;
						window.__gsiNonces = [...(window.__gsiNonces ?? []), cfg.nonce];
					},
					renderButton(el: HTMLElement) {
						const b = document.createElement("button");
						b.textContent = "Mock Google";
						b.setAttribute("data-testid", "mock-google");
						b.onclick = () => {
							window.__gsiCb?.({ credential: tok });
						};
						el.appendChild(b);
					},
					prompt() {},
				},
			},
		};
	}, idToken);
}
