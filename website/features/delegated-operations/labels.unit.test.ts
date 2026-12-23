import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { describe, expect, it } from "vitest";
import { delegatedCapabilityGroups } from "./labels";

const EVERY_CAPABILITY = Object.values(Capability)
	.filter((value) => typeof value === "string")
	.filter((name) => name !== "UNSPECIFIED")
	.map((name) => name.toLowerCase().replace("_", "."));

describe("delegatedCapabilityGroups", () => {
	it("lists every capability of the contract exactly once", () => {
		const labels = delegatedCapabilityGroups(EVERY_CAPABILITY).flatMap(
			(group) => group.labels,
		);
		expect(EVERY_CAPABILITY.length).toBeGreaterThan(0);
		expect(new Set(labels).size).toBe(EVERY_CAPABILITY.length);
		expect(labels).toHaveLength(EVERY_CAPABILITY.length);
	});

	it("groups by area and names each capability from the shared catalog", () => {
		expect(
			delegatedCapabilityGroups([
				"orders.fulfill",
				"posts.publish",
				"orders.read",
			]),
		).toEqual([
			{ area: "posts", labels: ["發布與下架貼文"] },
			{ area: "orders", labels: ["出貨", "查看訂單"] },
		]);
	});

	it("skips a capability the catalog does not know", () => {
		expect(delegatedCapabilityGroups(["posts.teleport"])).toEqual([]);
	});
});
