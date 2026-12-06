import { FolderOpen } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate } from "react-router-dom";
import { openLocalWorkspace, relocateWorkspace, workspacesKey } from "@/api/workspaces";
import { Button } from "@/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { ScrollArea } from "@/components/ui/scroll-area";
import { http } from "@/lib/http";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ErrorNotice } from "@/components/ui/page-layout";
import { preserveEnvironment } from "@/features/environment-context/environment";
import { useSWRConfig } from "swr";
import { workspacePath } from "@/router/paths";
import type { WorkspaceRegistryEntry } from "@/types/api";

export function OpenWorkspace({ workspace }: { workspace?: WorkspaceRegistryEntry }) {
	const { t } = useTranslation();
	const { search } = useLocation();
	const navigate = useNavigate();
	const { mutate } = useSWRConfig();
	const title = t(workspace ? "workspaces.directoryPicker.relocate" : "dashboard.openWorkspace");
	const description = workspace
		? "workspaces.directoryPicker.relocateDescription"
		: "workspaces.directoryPicker.openDescription";
	const [path, setPath] = useState(workspace?.root ?? "");
	const [showPathForm, setShowPathForm] = useState(false);
	const [busy, setBusy] = useState(false);
	const busyRef = useRef(false);
	const [error, setError] = useState("");

	const [listing, setListing] = useState<{
		path: string;
		parent: string;
		directories: string[];
		roots: string[];
	}>();
	async function browse(directory: string, fallbackHome = false) {
		if (busyRef.current) return;
		busyRef.current = true;
		setBusy(true);
		setError("");
		try {
			const result = await http.get<NonNullable<typeof listing>>("/directories", {
				params: { path: directory },
			});
			setListing(result);
			setPath(result.path);
		} catch (e) {
			if (fallbackHome && directory !== "") {
				try {
					const fallback = await http.get<NonNullable<typeof listing>>("/directories", {
						params: { path: "" },
					});
					setListing(fallback);
					setPath(fallback.path);
					return;
				} catch {
					// Keep original error below if home lookup also fails.
				}
			}
			setError((e as { message?: string }).message ?? String(e));
		} finally {
			busyRef.current = false;
			setBusy(false);
		}
	}
	async function openDirectory(rawDirectory: string) {
		const directory = rawDirectory.trim();
		if (!directory || busyRef.current) return;
		busyRef.current = true;
		setError("");
		setBusy(true);
		let entry;
		try {
			setPath(directory);
			entry = workspace
				? await relocateWorkspace(workspace.entryId, directory)
				: await openLocalWorkspace(directory);
		} catch (error) {
			setError((error as { message?: string }).message ?? String(error));
			setShowPathForm(true);
			busyRef.current = false;
			setBusy(false);
			return;
		}
		busyRef.current = false;
		setBusy(false);
		setShowPathForm(false);
		void mutate(workspacesKey);
		navigate(preserveEnvironment(workspacePath(entry.entryId), search));
	}

	return (
		<>
			<Button
				variant={workspace ? "outline" : "default"}
				disabled={busy}
				onClick={() => {
					setShowPathForm(true);
					const initial = workspace?.status === "missing" ? "" : (workspace?.root ?? "");
					void browse(initial, true);
				}}
			>
				<FolderOpen />
				{title}
			</Button>
			<Dialog open={showPathForm} onOpenChange={(open) => !busy && setShowPathForm(open)}>
				<DialogContent showCloseButton={!busy}>
					<DialogHeader>
						<DialogTitle>{title}</DialogTitle>
						<DialogDescription>{t(description)}</DialogDescription>
					</DialogHeader>
					<form
						className="flex flex-col gap-4"
						onSubmit={(event) => {
							event.preventDefault();
							void openDirectory(path);
						}}
					>
						<div className="flex flex-col gap-2">
							<Label htmlFor="workspace-path">{t("workspaces.overview.directory")}</Label>
							<div className="flex gap-2">
								<Input
									id="workspace-path"
									value={path}
									onChange={(event) => setPath(event.target.value)}
									disabled={busy}
									required
								/>
								{
									<Button
										type="button"
										variant="outline"
										disabled={busy}
										onClick={() => void browse(path)}
									>
										<FolderOpen />
										{t("workspaces.directoryPicker.browse")}
									</Button>
								}
							</div>
						</div>
						{listing && (
							<ScrollArea className="h-48 rounded-md border">
								<div className="flex flex-col gap-1 p-2">
									{listing.parent && (
										<Button
											type="button"
											variant="ghost"
											className="justify-start"
											disabled={busy}
											onClick={() => void browse(listing.parent)}
										>
											{t("dashboard.parent")}
										</Button>
									)}
									{[...listing.roots, ...listing.directories].map((directory) => (
										<Button
											key={directory}
											type="button"
											variant="ghost"
											className="justify-start"
											disabled={busy}
											onClick={() => void browse(directory)}
										>
											<FolderOpen className="shrink-0" />
											<span className="min-w-0 truncate">
												{directory.split(/[\\/]/).filter(Boolean).at(-1) ?? directory}
											</span>
										</Button>
									))}
								</div>
							</ScrollArea>
						)}
						{error && <ErrorNotice>{error}</ErrorNotice>}
						<DialogFooter>
							<Button
								type="button"
								variant="outline"
								disabled={busy}
								onClick={() => setShowPathForm(false)}
							>
								{t("form.cancel")}
							</Button>
							<Button type="submit" disabled={busy}>
								{busy ? t("dashboard.working") : title}
							</Button>
						</DialogFooter>
					</form>
				</DialogContent>
			</Dialog>
		</>
	);
}
