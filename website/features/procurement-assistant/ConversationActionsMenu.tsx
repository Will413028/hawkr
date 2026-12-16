"use client";

import * as React from "react";
import { createPortal } from "react-dom";
import AppIcon from "@/components/shared/AppIcon";

interface ConversationActionsMenuProps {
	label: string;
	onRename: () => void;
	onDelete: () => void;
}

const MENU_WIDTH = 148;

const VIEWPORT_EDGE = 12;

type MenuPosition = { left: number; top: number };

export default function ConversationActionsMenu({
	label,
	onRename,
	onDelete,
}: ConversationActionsMenuProps) {
	const [open, setOpen] = React.useState(false);
	const [position, setPosition] = React.useState<MenuPosition | null>(null);
	const rootRef = React.useRef<HTMLSpanElement | null>(null);
	const menuRef = React.useRef<HTMLDivElement | null>(null);
	const triggerRef = React.useRef<HTMLButtonElement | null>(null);
	const firstItemRef = React.useRef<HTMLButtonElement | null>(null);

	const close = React.useCallback((returnFocus: boolean) => {
		setOpen(false);
		if (returnFocus) triggerRef.current?.focus();
	}, []);

	const reposition = React.useCallback((): boolean => {
		const rect = triggerRef.current?.getBoundingClientRect();
		if (!rect) return false;
		if (rect.bottom < 0 || rect.top > window.innerHeight) return false;
		setPosition({
			left: Math.max(VIEWPORT_EDGE, rect.right - MENU_WIDTH),
			top: rect.bottom + 4,
		});
		return true;
	}, []);

	React.useLayoutEffect(() => {
		if (!open || !position) return;
		const menu = menuRef.current;
		const rect = triggerRef.current?.getBoundingClientRect();
		if (!menu || !rect) return;
		const height = menu.offsetHeight;
		if (position.top + height <= window.innerHeight - VIEWPORT_EDGE) return;
		const flipped = rect.top - height - 4;
		if (flipped < VIEWPORT_EDGE) return;
		setPosition({ left: position.left, top: flipped });
	}, [open, position]);

	const openMenu = React.useCallback(() => {
		if (reposition()) setOpen(true);
	}, [reposition]);

	React.useEffect(() => {
		if (!open) return;
		const onPointerDown = (event: PointerEvent) => {
			const target = event.target as Node;
			if (rootRef.current?.contains(target)) return;
			if (menuRef.current?.contains(target)) return;
			close(false);
		};
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === "Escape") {
				event.stopPropagation();
				close(true);
			}
		};
		const onScrollOrResize = () => {
			if (!reposition()) close(false);
		};
		document.addEventListener("pointerdown", onPointerDown, true);
		document.addEventListener("keydown", onKeyDown, true);
		window.addEventListener("scroll", onScrollOrResize, true);
		window.addEventListener("resize", onScrollOrResize);
		return () => {
			document.removeEventListener("pointerdown", onPointerDown, true);
			document.removeEventListener("keydown", onKeyDown, true);
			window.removeEventListener("scroll", onScrollOrResize, true);
			window.removeEventListener("resize", onScrollOrResize);
		};
	}, [open, close, reposition]);

	React.useEffect(() => {
		if (open) firstItemRef.current?.focus();
	}, [open]);

	return (
		<span className="chat-sidebar__agent-menu" ref={rootRef}>
			<button
				type="button"
				ref={triggerRef}
				className="chat-sidebar__agent-action"
				aria-label={`管理對話「${label}」`}
				aria-haspopup="menu"
				aria-expanded={open}
				onClick={() => (open ? close(false) : openMenu())}
			>
				<AppIcon name="more" size={16} />
			</button>
			{open && position
				? createPortal(
						<div
							ref={menuRef}
							className="chat-sidebar__agent-menu-list"
							role="menu"
							style={position}
						>
							<button
								type="button"
								role="menuitem"
								ref={firstItemRef}
								onClick={() => {
									close(false);
									onRename();
								}}
							>
								<AppIcon name="edit" size={16} aria-hidden="true" />
								重新命名
							</button>
							<button
								type="button"
								role="menuitem"
								className="chat-sidebar__agent-menu-item--danger"
								onClick={() => {
									close(false);
									onDelete();
								}}
							>
								<AppIcon name="delete" size={16} aria-hidden="true" />
								刪除對話
							</button>
						</div>,
						document.body,
					)
				: null}
		</span>
	);
}
