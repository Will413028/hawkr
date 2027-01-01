const RESOURCE_ID = /^[A-Za-z0-9-]{1,64}$/;

export function isResourceId(value: string): boolean {
	return RESOURCE_ID.test(value);
}
