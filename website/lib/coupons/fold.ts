export function foldOf(percentOff: number): number {
	const rest = 100 - percentOff;
	return rest < 10 || rest % 10 === 0 ? rest / 10 : rest;
}
