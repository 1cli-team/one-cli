import { ScrollArea as ScrollAreaPrimitive } from "@base-ui/react/scroll-area";
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

type Orientation = "vertical" | "horizontal" | "both";

function ScrollAreaRoot({ className, ...props }: ComponentProps<typeof ScrollAreaPrimitive.Root>) {
	return (
		<ScrollAreaPrimitive.Root
			data-slot="scroll-area"
			className={cn(
				"relative isolate grid min-h-0 min-w-0 grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] overflow-hidden",
				className,
			)}
			{...props}
		/>
	);
}

function ScrollAreaViewport({
	orientation = "vertical",
	className,
	style,
	children,
	...props
}: ComponentProps<typeof ScrollAreaPrimitive.Viewport> & { orientation?: Orientation }) {
	return (
		<ScrollAreaPrimitive.Viewport
			data-slot="scroll-area-viewport"
			className={cn(
				"relative z-0 size-full min-h-0 min-w-0 rounded-[inherit] outline-none focus-visible:ring-[3px] focus-visible:ring-inset focus-visible:ring-ring/50",
				className,
			)}
			style={{
				...(orientation === "vertical" ? { overflowX: "hidden" } : undefined),
				...(orientation === "horizontal" ? { overflowY: "hidden" } : undefined),
				...style,
			}}
			{...props}
		>
			<ScrollAreaPrimitive.Content className={orientation === "vertical" ? "min-w-0!" : undefined}>
				{children}
			</ScrollAreaPrimitive.Content>
		</ScrollAreaPrimitive.Viewport>
	);
}

function ScrollBar({
	className,
	orientation = "vertical",
	...props
}: ComponentProps<typeof ScrollAreaPrimitive.Scrollbar>) {
	return (
		<ScrollAreaPrimitive.Scrollbar
			data-slot="scroll-area-scrollbar"
			orientation={orientation}
			className={cn(
				"flex touch-none select-none p-px transition-colors",
				orientation === "vertical"
					? "w-2.5 border-l border-transparent"
					: "h-2.5 flex-col border-t border-transparent",
				className,
			)}
			{...props}
		>
			<ScrollAreaPrimitive.Thumb
				data-slot="scroll-area-thumb"
				className="relative flex-1 rounded-full bg-border"
			/>
		</ScrollAreaPrimitive.Scrollbar>
	);
}

function ScrollArea({
	children,
	orientation = "vertical",
	viewportProps,
	...props
}: ComponentProps<typeof ScrollAreaRoot> & {
	orientation?: Orientation;
	viewportProps?: ComponentProps<typeof ScrollAreaPrimitive.Viewport>;
}) {
	return (
		<ScrollAreaRoot {...props}>
			<ScrollAreaViewport orientation={orientation} {...viewportProps}>
				{children}
			</ScrollAreaViewport>
			{orientation !== "horizontal" && <ScrollBar />}
			{orientation !== "vertical" && <ScrollBar orientation="horizontal" />}
			{orientation === "both" && <ScrollAreaPrimitive.Corner />}
		</ScrollAreaRoot>
	);
}

export { ScrollArea, ScrollAreaRoot, ScrollAreaViewport, ScrollBar };
