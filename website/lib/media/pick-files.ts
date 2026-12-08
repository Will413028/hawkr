export function takePickedFiles(input: HTMLInputElement): File[] {
	const picked = Array.from(input.files ?? []);
	input.value = "";
	return picked;
}
