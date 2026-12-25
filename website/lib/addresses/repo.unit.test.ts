import { describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({
	createAddress: vi.fn(),
	updateAddress: vi.fn(),
	getAddress: vi.fn(),
	listAddresses: vi.fn(),
}));

vi.mock("../connect/buyer", () => ({ buyerAppClient: () => rpc }));

import {
	addressText,
	changedAddressArea,
	createAddress,
	fetchAddressBook,
	fetchAddresses,
	setDefaultAddress,
	updateAddress,
} from "./repo";

describe("address etag", () => {
	it("uses the version loaded with the form and surfaces a stale version", async () => {
		rpc.updateAddress.mockReset().mockRejectedValue(new Error("版本衝突"));
		rpc.getAddress.mockReset().mockResolvedValue({ address: { etag: "v2" } });
		await expect(
			updateAddress("12", "v1", {
				receiverName: "甲",
				receiverPhone: "0912345678",
				isDefault: false,
				address: {
					regionCode: "TW",
					administrativeArea: "63000",
					locality: "63000050",
					addressLines: ["一號"],
				},
			}),
		).rejects.toThrow("版本衝突");
		expect(rpc.getAddress).not.toHaveBeenCalled();
		expect(rpc.updateAddress.mock.calls[0][0].address.etag).toBe("v1");
	});

	it("sets default with one write using the loaded version", async () => {
		rpc.updateAddress.mockReset().mockResolvedValue({});
		rpc.getAddress.mockReset();
		await setDefaultAddress("12", "v1");
		expect(rpc.updateAddress).toHaveBeenCalledOnce();
		expect(rpc.getAddress).not.toHaveBeenCalled();
		expect(rpc.updateAddress.mock.calls[0][0]).toMatchObject({
			address: { id: "12", etag: "v1", defaultAddress: true },
			updateMask: { paths: ["default_address"] },
		});
	});
});

describe("address list", () => {
	it("requests one page of 20", async () => {
		rpc.listAddresses.mockReset().mockResolvedValue({
			addresses: [{ id: "1", etag: "v1", defaultAddress: true }],
			nextPageToken: "",
		});
		const addresses = await fetchAddresses();
		expect(rpc.listAddresses).toHaveBeenCalledOnce();
		expect(rpc.listAddresses).toHaveBeenCalledWith({ pageSize: 20 });
		expect(addresses.map((a) => a.id)).toEqual(["1"]);
	});

	it("keeps reading while the response carries next_page_token", async () => {
		rpc.listAddresses
			.mockReset()
			.mockResolvedValueOnce({
				addresses: [{ id: "1", etag: "v1", defaultAddress: true }],
				nextPageToken: "p2",
			})
			.mockResolvedValueOnce({
				addresses: [{ id: "2", etag: "v1", defaultAddress: false }],
				nextPageToken: "",
			});
		const addresses = await fetchAddresses();
		expect(rpc.listAddresses).toHaveBeenCalledTimes(2);
		expect(rpc.listAddresses.mock.calls[1][0]).toEqual({
			pageSize: 20,
			pageToken: "p2",
		});
		expect(addresses.map((a) => a.id)).toEqual(["1", "2"]);
	});
});

describe("address wire shape", () => {
	const input = {
		receiverName: "甲",
		receiverPhone: "0912345678",
		regionCode: "TW",
		administrativeArea: "63000",
		locality: "63000050",
		addressLines: ["一號"],
		isDefault: false,
	};

	const updateInput = {
		receiverName: input.receiverName,
		receiverPhone: input.receiverPhone,
		isDefault: false,
		address: {
			regionCode: "TW",
			administrativeArea: input.administrativeArea,
			locality: input.locality,
			addressLines: input.addressLines,
		},
	};

	it("writes postal_address as one mask path on update", async () => {
		rpc.updateAddress.mockReset().mockResolvedValue({});
		await updateAddress("12", "v1", updateInput);
		const request = rpc.updateAddress.mock.calls[0][0];
		expect(request.address.postalAddress).toEqual({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			addressLines: ["一號"],
		});
		expect(request.updateMask.paths).toContain("postal_address");
		expect(request.updateMask.paths).not.toContain("city");
		expect(request.updateMask.paths).not.toContain("detail_address");
	});

	it("lists exactly the fields the form owns in the update mask", async () => {
		rpc.updateAddress.mockReset().mockResolvedValue({});
		await updateAddress("12", "v1", updateInput);
		expect(rpc.updateAddress.mock.calls[0][0].updateMask.paths).toEqual([
			"receiver_name",
			"receiver_phone",
			"postal_address",
			"default_address",
		]);
	});

	it("sends postalAddress on create and reads it back", async () => {
		rpc.createAddress.mockReset().mockResolvedValue({
			address: {
				id: "1",
				etag: "v1",
				postalAddress: {
					regionCode: "TW",
					postalCode: "100",
					administrativeArea: "63000",
					locality: "63000050",
					addressLines: ["一號"],
				},
			},
		});
		const created = await createAddress(input);
		expect(rpc.createAddress.mock.calls[0][0].address.postalAddress).toEqual({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			addressLines: ["一號"],
		});
		expect(created && addressText(created, "zh-TW")).toBe("臺北市中正區一號");
	});
});

describe("unchanged address on update", () => {
	const loaded = {
		regionCode: "TW",
		postalCode: "100",
		administrativeArea: "63000",
		locality: "63000050",
		addressLines: ["一號", "二樓"],
	};

	it("keeps postal_address out of the mask and the request when only the receiver changes", async () => {
		rpc.updateAddress.mockReset().mockResolvedValue({});
		const address = changedAddressArea(loaded, {
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			detail: "一號 二樓",
		});
		expect(address).toBeUndefined();
		await updateAddress("12", "v1", {
			receiverName: "乙",
			receiverPhone: "0912345678",
			isDefault: false,
		});
		const request = rpc.updateAddress.mock.calls[0][0];
		expect(request.updateMask.paths).not.toContain("postal_address");
		expect(request.address).not.toHaveProperty("postalAddress");
	});

	it("sends one line and lists postal_address once the detail changes", async () => {
		rpc.updateAddress.mockReset().mockResolvedValue({});
		const address = changedAddressArea(loaded, {
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			detail: "一號 三樓",
		});
		await updateAddress("12", "v1", {
			receiverName: "乙",
			receiverPhone: "0912345678",
			isDefault: false,
			...(address ? { address } : {}),
		});
		const request = rpc.updateAddress.mock.calls[0][0];
		expect(request.updateMask.paths).toContain("postal_address");
		expect(request.address.postalAddress).toEqual({
			regionCode: "TW",
			administrativeArea: "63000",
			locality: "63000050",
			addressLines: ["一號 三樓"],
		});
	});

	it("treats a changed county or town as a change", () => {
		expect(
			changedAddressArea(loaded, {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000010",
				detail: "一號 二樓",
			}),
		).toBeDefined();
	});
});

describe("address of a country without a dataset", () => {
	const body = {
		regionCode: "JP",
		administrativeArea: "東京都",
		locality: "千代田区",
		postalCode: "100-0001",
		addressLines: ["千代田 1-1"],
	};
	const loaded = { ...body };

	it("sends the typed postal code on create", async () => {
		rpc.createAddress.mockReset().mockResolvedValue({});
		await createAddress({
			receiverName: "佐藤",
			receiverPhone: "09012345678",
			isDefault: false,
			...body,
		});
		expect(rpc.createAddress.mock.calls[0][0].address.postalAddress).toEqual(
			body,
		);
	});

	it("treats a changed postal code or country as a change", () => {
		const same = { ...body, detail: "千代田 1-1" };
		expect(changedAddressArea(loaded, same)).toBeUndefined();
		expect(
			changedAddressArea(loaded, { ...same, postalCode: "100-0002" }),
		).toMatchObject({ postalCode: "100-0002" });
		expect(
			changedAddressArea(loaded, { ...same, regionCode: "US" }),
		).toMatchObject({ regionCode: "US" });
	});

	it("reads the country and the enabled countries from the list", async () => {
		rpc.listAddresses.mockReset().mockResolvedValue({
			addresses: [{ id: "1", etag: "v1", postalAddress: body }],
			nextPageToken: "",
			enabledRegionCodes: ["TW", "JP"],
		});
		const book = await fetchAddressBook();
		expect(book.enabledRegionCodes).toEqual(["TW", "JP"]);
		expect(book.addresses[0]?.regionCode).toBe("JP");
	});
});
