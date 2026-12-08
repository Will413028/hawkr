export class DescriptionEditorEcho {
	private signature: string;
	private pending: string[] = [];

	constructor(initialSignature: string) {
		this.signature = initialSignature;
	}

	isCurrent(signature: string): boolean {
		return signature === this.signature;
	}

	adopt(signature: string): void {
		this.signature = signature;
	}

	emit(signature: string): void {
		this.signature = signature;
		this.pending.push(signature);
	}

	receive(signature: string): "echo" | "external" {
		const index = this.pending.indexOf(signature);
		if (index >= 0) {
			this.pending.splice(0, index + 1);
			return "echo";
		}
		if (signature === this.signature) return "echo";
		this.pending = [];
		this.signature = signature;
		return "external";
	}
}
