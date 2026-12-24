import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
	type Authorization,
	AuthorizationSource,
	CapabilityDescriptorSchema,
	DelegationAdminService,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { authorization } from "./fixtures/delegation-fixtures";
import {
	byId,
	click,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const DelegationAuthorizationDialog = requireFromTest(
	"../src/features/delegated-operations/components/DelegationAuthorizationDialog",
).default as unknown;

const NOTE = "需要賣家同意的依據（合作合約或工單），平台政策不能授予";
const CAPABILITIES = [
	create(CapabilityDescriptorSchema, {
		capability: Capability.ORDERS_READ,
		riskLevel: RiskLevel.LOW,
	}),
	create(CapabilityDescriptorSchema, {
		capability: Capability.ORDERS_REFUND,
		riskLevel: RiskLevel.HIGH,
		dependsOn: [Capability.ORDERS_READ],
	}),
];

async function openDialog(current: Authorization | null = null) {
	const sent: { source: AuthorizationSource; capabilities: Capability[] }[] =
		[];
	const transport = createRouterTransport(({ service }) => {
		service(DelegationAdminService, {
			grantAuthorization: (req) => {
				sent.push({ source: req.source, capabilities: req.capabilities });
				return { authorization: authorization(), outcome: 1 };
			},
		});
	});
	const view = mount(
		React.createElement(DelegationAuthorizationDialog, {
			mode: current ? "update" : "grant",
			storeId: "2685914682",
			storeName: "梨山盛花園",
			current,
			catalog: { capabilities: CAPABILITIES },
			catalogLoading: false,
			onClose: () => {},
			onSaved: () => {},
		}),
		transport,
	);
	await view.render({ settle: false });
	return sent;
}

const boxes = () =>
	[
		...dom.window.document.querySelectorAll('input[type="checkbox"]'),
	] as HTMLInputElement[];

const choose = (source: AuthorizationSource) =>
	clickElement(
		dom.window.document.querySelector(
			`input[name="authorizationSource"][value="${source}"]`,
		) as Element,
	);

const dialogText = () => dom.window.document.body.textContent ?? "";

test("a stored platform policy grant with refunds can still drop them", async () => {
	await openDialog(
		authorization({
			source: AuthorizationSource.PLATFORM_POLICY,
			capabilities: [Capability.ORDERS_READ, Capability.ORDERS_REFUND],
		}),
	);
	assert.equal(boxes()[1].disabled, false);
	await clickElement(boxes()[1]);
	assert.deepEqual(
		boxes().map((b) => b.checked),
		[true, false],
	);
	assert.equal(boxes()[1].disabled, true);
});

test("choosing platform policy drops the refund capability and locks it", async () => {
	const sent = await openDialog();
	await choose(AuthorizationSource.CONTRACT);
	await clickElement(boxes()[1]);
	assert.deepEqual(
		boxes().map((b) => b.checked),
		[true, true],
	);
	assert.ok(!dialogText().includes(NOTE));

	await choose(AuthorizationSource.PLATFORM_POLICY);
	assert.deepEqual(
		boxes().map((b) => b.checked),
		[true, false],
	);
	assert.equal(boxes()[1].disabled, true);
	assert.ok(dialogText().includes(NOTE));

	setValue(byId("adm-authorization-reference"), "POL-2026-01");
	setValue(byId("adm-authorization-reason"), "協助查詢");
	await click("開通授權");
	await until(() => sent.length === 1, "送出授權");
	assert.deepEqual(sent[0], {
		source: AuthorizationSource.PLATFORM_POLICY,
		capabilities: [Capability.ORDERS_READ],
	});
});

for (const source of [
	AuthorizationSource.CONTRACT,
	AuthorizationSource.TICKET,
]) {
	test(`refunds can be granted with ${AuthorizationSource[source]}`, async () => {
		await openDialog();
		await choose(AuthorizationSource.PLATFORM_POLICY);
		await choose(source);
		assert.equal(boxes()[1].disabled, false);
		await clickElement(boxes()[1]);
		assert.equal(boxes()[1].checked, true);
		assert.ok(!dialogText().includes(NOTE));
	});
}
