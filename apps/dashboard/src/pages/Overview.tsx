import { KeyRound, Layers3, LockKeyhole, RefreshCw } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import useSWR from "swr";
import { message } from "@/api/session";
import { getWorkspaceEnvironment, workspaceEnvironmentKey } from "@/api/workspace";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DiscardDialog } from "@/components/ui/discard-dialog";
import { ErrorNotice, PageContent, PageHeader, StatePanel } from "@/components/ui/page-layout";
import { Skeleton } from "@/components/ui/skeleton";
import { environmentFromSearch } from "@/features/environment-context/environment";
import { useEnvironmentDirtyStore } from "@/features/environment-context/environment-dirty-store";
import { InfisicalBindingDialog } from "@/features/infisical-binding/InfisicalBindingDialog";
import { WorkspaceSecrets } from "@/features/secrets/WorkspaceSecrets";
import type { OverviewProject } from "@/types/api";

export function Overview({
	projects,
	environments,
	workspaceEntryId,
	initialFocusPath,
	readOnly,
}: {
	projects: OverviewProject[];
	environments?: readonly string[];
	workspaceEntryId: string;
	initialFocusPath?: string;
	readOnly?: boolean;
}) {
	const { t } = useTranslation();
	const { search } = useLocation();
	const environment = environmentFromSearch(search);
	const [bindingOpen, setBindingOpen] = useState(false);
	const [discardOpen, setDiscardOpen] = useState(false);
	const [bindingVersion, setBindingVersion] = useState(0);

	const settings = useSWR(
		workspaceEnvironmentKey(workspaceEntryId, environment),
		() => getWorkspaceEnvironment(workspaceEntryId, environment),
		{ keepPreviousData: true },
	);

	function openBinding() {
		if (useEnvironmentDirtyStore.getState().dirty) setDiscardOpen(true);
		else setBindingOpen(true);
	}

	const availableEnvironments = settings.data?.environments.length
		? settings.data.environments
		: (environments ?? []);

	return (
		<div className="h-full overflow-y-auto p-4 ud-md:p-6">
			<PageContent className="h-full min-h-0">
				<PageHeader
					title={t("navigation.environmentVariables")}
					actions={
						<>
							{readOnly ? (
								<Badge variant="muted">
									<LockKeyhole />
									{t("projectInspector.manifestReadOnly")}
								</Badge>
							) : null}
							<Button variant="outline" disabled={readOnly} onClick={openBinding}>
								{t("binding.storageProject")}
							</Button>
						</>
					}
				/>
				{readOnly && (
					<Alert className="shrink-0">
						<Layers3 />
						<AlertTitle>{t("workspaces.conflict.title")}</AlertTitle>
						<AlertDescription>{t("workspaces.conflict.description")}</AlertDescription>
					</Alert>
				)}
				{settings.error ? (
					<ErrorNotice
						action={
							<Button variant="outline" size="sm" onClick={() => void settings.mutate()}>
								<RefreshCw />
								{t("secrets.retry")}
							</Button>
						}
					>
						{message(settings.error)}
					</ErrorNotice>
				) : settings.isLoading && !settings.data ? (
					<div
						role="status"
						aria-label={t("workspaces.loading")}
						className="flex min-h-0 flex-1 flex-col gap-4"
					>
						<Skeleton className="h-20" />
						<Skeleton className="min-h-0 flex-1" />
					</div>
				) : settings.data?.backend === "infisical" ? (
					<WorkspaceSecrets
						key={`${workspaceEntryId}:${bindingVersion}`}
						workspaceEntryId={workspaceEntryId}
						environment={environment}
						environments={availableEnvironments}
						projectId={settings.data.projectId}
						projects={projects}
						initialFocusPath={initialFocusPath}
						readOnly={readOnly}
					/>
				) : (
					<StatePanel
						framed
						icon={KeyRound}
						title={t("secrets.unavailableTitle")}
						description={t("secrets.unavailableDescription")}
					>
						{!readOnly && <Button onClick={openBinding}>{t("binding.storageProject")}</Button>}
					</StatePanel>
				)}
				{bindingOpen && !readOnly && (
					<InfisicalBindingDialog
						open={bindingOpen}
						onOpenChange={setBindingOpen}
						workspaceEntryId={workspaceEntryId}
						environment={environment}
						onBound={() => {
							setBindingVersion((version) => version + 1);
							void settings.mutate();
						}}
					/>
				)}
				<DiscardDialog
					open={discardOpen && !readOnly}
					onOpenChange={setDiscardOpen}
					onDiscard={() => {
						useEnvironmentDirtyStore.getState().discardAll();
						setDiscardOpen(false);
						setBindingOpen(true);
					}}
				/>
			</PageContent>
		</div>
	);
}
