import { useLayoutEffect, useRef, useState } from "react";
import { Outlet, useLocation, useMatch, useMatches } from "react-router-dom";
import { AppSidebar } from "@/components/AppSidebar";
import { TopBar } from "@/components/TopBar";
import { ScrollArea } from "@/components/ui/scroll-area";
import { NavigationGuard } from "@/router/NavigationGuard";
import { cn } from "@/lib/utils";

export function App() {
	const { pathname, search } = useLocation();
	const entryId = useMatch("/workspaces/:entryId/*")?.params.entryId;
	const credentialsMode = useMatches().some((route) => route.handle === "shared-credentials");
	const [mobileOpen, setMobileOpen] = useState(false);
	const homeTo = useRef("/workspaces");
	const mainViewport = useRef<HTMLDivElement>(null);
	const scrollPositions = useRef(new Map<string, number>());
	if (pathname === "/workspaces") homeTo.current = `${pathname}${search}`;
	useLayoutEffect(() => {
		setMobileOpen(false);
		const element = mainViewport.current;
		if (!element) return;
		element.scrollTop = scrollPositions.current.get(pathname) ?? 0;
	}, [pathname]);
	return (
		<div className="flex h-dvh min-w-0 overflow-hidden bg-background text-foreground">
			<NavigationGuard />
			<AppSidebar
				entryId={entryId}
				homeTo={homeTo.current}
				mobileOpen={mobileOpen}
				onMobileOpenChange={setMobileOpen}
			/>
			<div className="flex min-w-0 flex-1 flex-col">
				<TopBar
					homeTo={homeTo.current}
					credentialsMode={credentialsMode}
					onOpenNavigation={() => setMobileOpen(true)}
				/>
				<main className="min-h-0 min-w-0 flex-1 overflow-hidden">
					{entryId && !credentialsMode ? (
						<Outlet />
					) : (
						<ScrollArea
							className="h-full"
							viewportProps={{
								ref: mainViewport,
								onScroll: (event) =>
									scrollPositions.current.set(pathname, event.currentTarget.scrollTop),
								className: cn("p-4 ud-md:p-6", credentialsMode && "[&>div]:h-full"),
							}}
						>
							<div
								className={cn("mx-auto w-full max-w-[1600px]", credentialsMode && "h-full min-h-0")}
							>
								<Outlet />
							</div>
						</ScrollArea>
					)}
				</main>
			</div>
		</div>
	);
}
