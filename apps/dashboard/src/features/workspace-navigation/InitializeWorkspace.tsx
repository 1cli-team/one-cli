import { Ellipsis } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate } from "react-router-dom";
import { useSWRConfig } from "swr";
import { preserveEnvironment } from "@/features/environment-context/environment";
import { Button } from "@/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogHeader,
	DialogTitle,
	DialogDescription,
	DialogFooter,
} from "@/components/ui/dialog";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ErrorNotice } from "@/components/ui/page-layout";
import { initializeWorkspace, workspacesKey } from "@/api/workspaces";
import { workspacePath } from "@/router/paths";
import type { WorkspaceRegistryEntry } from "@/types/api";

export function InitializeWorkspace({ workspace }: { workspace: WorkspaceRegistryEntry }) {
	const { t } = useTranslation();
	const { mutate } = useSWRConfig();
	const { search } = useLocation();
	const navigate = useNavigate();
	const menuTrigger = useRef<HTMLButtonElement>(null);
	const openingDialog = useRef(false);
	const submitting = useRef(false);
	const [open, setOpen] = useState(false);
	const [name, setName] = useState(workspace.name);
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	async function initialize() {
		const trimmed = name.trim();
		if (!trimmed || submitting.current) return;
		submitting.current = true;
		setBusy(true);
		setError("");
		let result;
		try {
			result = await initializeWorkspace(workspace.entryId, trimmed);
		} catch (error) {
			setError((error as { message?: string }).message ?? String(error));
			submitting.current = false;
			setBusy(false);
			return;
		}
		submitting.current = false;
		setBusy(false);
		setOpen(false);
		void mutate(workspacesKey);
		navigate(preserveEnvironment(workspacePath(result.entryId), search));
	}
	return (
		<>
			<DropdownMenu modal={false}>
				<DropdownMenuTrigger asChild>
					<Button ref={menuTrigger} variant="outline">
						<Ellipsis data-icon="inline-start" />
						{t("workspaces.overview.moreActions")}
					</Button>
				</DropdownMenuTrigger>
				<DropdownMenuContent
					align="end"
					onCloseAutoFocus={(event) => {
						if (openingDialog.current) {
							openingDialog.current = false;
							event.preventDefault();
						}
					}}
				>
					<DropdownMenuGroup>
						<DropdownMenuItem
							onSelect={() => {
								openingDialog.current = true;
								setOpen(true);
							}}
						>
							{t("workspaces.initialize")}
						</DropdownMenuItem>
					</DropdownMenuGroup>
				</DropdownMenuContent>
			</DropdownMenu>
			<Dialog
				open={open}
				onOpenChange={(value) => {
					if (!busy) setOpen(value);
				}}
			>
				<DialogContent
					showCloseButton={!busy}
					onCloseAutoFocus={(event) => {
						if (menuTrigger.current?.isConnected) {
							event.preventDefault();
							menuTrigger.current.focus();
						}
					}}
				>
					<DialogHeader>
						<DialogTitle>{t("workspaces.initialize")}</DialogTitle>
						<DialogDescription>
							{t("workspaces.initializeDescription", { path: workspace.root })}
						</DialogDescription>
					</DialogHeader>
					<form
						onSubmit={(event) => {
							event.preventDefault();
							void initialize();
						}}
						className="space-y-4"
					>
						<div className="space-y-2">
							<Label htmlFor="workspace-name">{t("workspaces.initializeName")}</Label>
							<Input
								id="workspace-name"
								value={name}
								onChange={(event) => setName(event.target.value)}
								required
								disabled={busy}
							/>
						</div>
						{error && <ErrorNotice>{error}</ErrorNotice>}
						<DialogFooter>
							<Button
								type="button"
								variant="outline"
								disabled={busy}
								onClick={() => setOpen(false)}
							>
								{t("form.cancel")}
							</Button>
							<Button type="submit" disabled={busy}>
								{busy ? t("dashboard.working") : t("workspaces.initialize")}
							</Button>
						</DialogFooter>
					</form>
				</DialogContent>
			</Dialog>
		</>
	);
}
