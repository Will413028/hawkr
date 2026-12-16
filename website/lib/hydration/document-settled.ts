let settledPromise: Promise<void> | null = null;

export function whenDocumentSettled(): Promise<void> {
	if (typeof window === "undefined" || typeof document === "undefined") {
		return Promise.resolve();
	}
	if (settledPromise) return settledPromise;

	settledPromise = new Promise((resolve) => {
		let scheduled = false;
		const root = document.documentElement;
		const observer = new MutationObserver(() => trySettle());

		const finish = () => {
			observer.disconnect();
			window.removeEventListener("load", trySettle);
			window.requestAnimationFrame(() => {
				window.requestAnimationFrame(() => {
					root.setAttribute("data-hk-document-settled", "true");
					resolve();
				});
			});
		};

		function trySettle() {
			if (
				scheduled ||
				document.readyState !== "complete" ||
				root.classList.contains("initial-loader-active")
			) {
				return;
			}
			scheduled = true;
			finish();
		}

		observer.observe(root, {
			attributes: true,
			attributeFilter: ["class"],
		});
		window.addEventListener("load", trySettle, { once: true });
		trySettle();
	});

	return settledPromise;
}
