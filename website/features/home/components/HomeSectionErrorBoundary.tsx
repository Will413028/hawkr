"use client";

import { Component, type ReactNode } from "react";

type State = { failed: boolean };

export default class HomeSectionErrorBoundary extends Component<
	{ children: ReactNode; terminalOnError?: boolean },
	State
> {
	state: State = { failed: false };

	static getDerivedStateFromError(): State {
		return { failed: true };
	}

	render() {
		if (!this.state.failed) return this.props.children;
		return this.props.terminalOnError ? (
			<span data-hk-route-terminal-ready hidden />
		) : null;
	}
}
