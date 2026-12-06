import { FolderOpen } from "lucide-react";
import { useState } from "react";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ErrorNotice } from "@/components/ui/page-layout";
import { preserveEnvironment } from "@/features/environment-context/environment";
import { useSessionSWRConfig } from "@/lib/desktop/cache";
import { workspacePath } from "@/router/paths";
import type { WorkspaceRegistryEntry } from "@/types/api";

export function OpenWorkspace({ workspace }: { workspace?: WorkspaceRegistryEntry }) {
	const { t } = useTranslation();
	const { search } = useLocation();
	const navigate = useNavigate();
	const { mutate } = useSessionSWRConfig();
	const title = t(workspace ? "workspaces.directoryPicker.relocate" : "desktop.openWorkspace");
	const description = workspace
		? "workspaces.directoryPicker.relocateDescription"
		: "workspaces.directoryPicker.openDescription";
	const [path, setPath] = useState(workspace?.root ?? "");
	const [showPathForm, setShowPathForm] = useState(false);
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");

	async function openDirectory(typedPath?: string) {
		setError("");
		if (typedPath === undefined && !window.desktop) {
			setShowPathForm(true);
			return;
		}
		setBusy(true);
		try {
			const directory = typedPath ?? (await window.desktop?.chooseWorkspace());
			if (!directory) return;
			setPath(directory);
			const entry = workspace
				? await relocateWorkspace(workspace.entryId, directory)
				: await openLocalWorkspace(directory);
			await mutate(workspacesKey);
			setShowPathForm(false);
			navigate(preserveEnvironment(workspacePath(entry.entryId), search));
		} catch (error) {
			setError(error instanceof Error ? error.message : String(error));
			setShowPathForm(true);
		} finally {
			setBusy(false);
		}
	}

	return (
		<>
			<Button
				variant={workspace ? "outline" : "default"}
				disabled={busy}
				onClick={() => void openDirectory()}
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
								{window.desktop && (
									<Button
										type="button"
										variant="outline"
										disabled={busy}
										onClick={() => void openDirectory()}
									>
										<FolderOpen />
										{t("workspaces.directoryPicker.browse")}
									</Button>
								)}
							</div>
						</div>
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
								{busy ? t("desktop.working") : title}
							</Button>
						</DialogFooter>
					</form>
				</DialogContent>
			</Dialog>
		</>
	);
}
