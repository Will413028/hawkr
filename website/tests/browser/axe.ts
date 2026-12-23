import axe from "axe-core";
import { expect } from "vitest";
import { formatAxeViolations } from "@/tests/shared/axe-format";

async function overlaysFullyShown(label: string) {
	const deadline = performance.now() + 2000;
	const fading = () =>
		[...document.querySelectorAll("[data-hk-overlay-root]")].some(
			(overlay) => getComputedStyle(overlay).opacity !== "1",
		);
	while (fading()) {
		if (performance.now() > deadline) {
			throw new Error(`${label}: overlay not fully shown after 2000ms`);
		}
		await new Promise((resolve) => requestAnimationFrame(resolve));
	}
}

export async function expectNoAxeViolations(
	label: string,
	container: Element | Document = document,
) {
	for (let frame = 0; frame < 2; frame++) {
		await new Promise((resolve) => requestAnimationFrame(resolve));
	}
	await overlaysFullyShown(label);
	const running = document
		.getAnimations()
		.filter(
			(animation) =>
				animation.playState === "running" &&
				animation.effect?.getComputedTiming().iterations !== Infinity,
		);
	let timer: ReturnType<typeof setTimeout> | undefined;
	try {
		const outcome = await Promise.race([
			Promise.all(
				running.map((animation) => animation.finished.catch(() => undefined)),
			).then(() => "settled" as const),
			new Promise<"timeout">((resolve) => {
				timer = setTimeout(() => resolve("timeout"), 2000);
			}),
		]);
		if (outcome === "timeout") {
			const targets = running
				.filter((animation) => animation.playState === "running")
				.map((animation) => {
					const target = (animation.effect as KeyframeEffect | null)?.target;
					return target
						? `${target.tagName.toLowerCase()}${target.id ? `#${target.id}` : ""}`
						: "(no target)";
				});
			throw new Error(
				`${label}: animations still running after 2000ms: ${targets.join(", ")}`,
			);
		}
	} finally {
		clearTimeout(timer);
	}
	const { violations } = await axe.run(container, {
		rules: {
			region: { enabled: false },
			"landmark-one-main": { enabled: false },
			"page-has-heading-one": { enabled: false },
		},
	});
	const summary = formatAxeViolations(violations);
	expect(summary, `${label} has axe violations`).toEqual([]);
}
