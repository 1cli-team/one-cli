"use client";

import { ScrollArea as ScrollAreaPrimitive } from "@base-ui/react/scroll-area";
import { cn } from "@/lib/utils";

function ScrollArea({
	children,
	className,
	orientation = "vertical",
	viewportProps,
	...props
}: ScrollAreaPrimitive.Root.Props & {
	orientation?: "vertical" | "horizontal";
	viewportProps?: Pick<ScrollAreaPrimitive.Viewport.Props, "id" | "tabIndex">;
}) {
	return (
		<ScrollAreaPrimitive.Root
			data-slot="scroll-area"
			className={cn(
				"relative isolate grid min-h-0 min-w-0 grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] overflow-hidden",
				className,
			)}
			{...props}
		>
			<ScrollAreaPrimitive.Viewport
				data-slot="scroll-area-viewport"
				className="relative z-0 size-full min-h-0 min-w-0 rounded-[inherit] outline-none focus-visible:ring-[3px] focus-visible:ring-inset focus-visible:ring-ring/50"
				style={orientation === "vertical" ? { overflowX: "hidden" } : { overflowY: "hidden" }}
				{...viewportProps}
			>
				<ScrollAreaPrimitive.Content
					className={orientation === "vertical" ? "min-w-0!" : undefined}
				>
					{children}
				</ScrollAreaPrimitive.Content>
			</ScrollAreaPrimitive.Viewport>
			<ScrollAreaPrimitive.Scrollbar
				data-slot="scroll-area-scrollbar"
				orientation={orientation}
				className={cn(
					"flex touch-none select-none p-px transition-colors",
					orientation === "vertical"
						? "w-2.5 border-l border-transparent"
						: "h-2.5 flex-col border-t border-transparent",
				)}
			>
				<ScrollAreaPrimitive.Thumb
					data-slot="scroll-area-thumb"
					className="relative flex-1 rounded-full bg-border"
				/>
			</ScrollAreaPrimitive.Scrollbar>
		</ScrollAreaPrimitive.Root>
	);
}

export { ScrollArea };
