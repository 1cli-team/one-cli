import { AlertTriangle, ArrowLeft, FolderX, RefreshCw } from "lucide-react";
import type React from "react";
import { useTranslation } from "react-i18next";
import { Navigate, type RouteObject, useLocation, useMatch, useParams } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { PageContent, PageHeader, StatePanel } from "@/components/ui/page-layout";
import { Skeleton } from "@/components/ui/skeleton";
import { EnvironmentLink } from "@/features/environment-context/EnvironmentLink";
import { Overview } from "@/pages/Overview";
import { App } from "@/App";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { useWorkspace } from "@/features/workspace-navigation/useWorkspace";
import { WorkspaceOverview } from "@/features/workspace-navigation/WorkspaceOverview";
import { workspacePath, workspaceVariablesPath } from "./paths";
import { AccountSettings } from "@/features/infisical-session/AccountSettings";
import { GlobalVariables } from "@/features/global-variables/GlobalVariables";

import { OpenWorkspace } from "@/features/workspace-navigation/OpenWorkspace";
import { preserveEnvironment } from "@/features/environment-context/environment";
import { WorkspaceHome } from "@/pages/WorkspaceHome";
import type { WorkspaceRegistryEntry } from "@/types/api";

const NotFoundRoute: React.FC = () => {
	const { t } = useTranslation();
	const workspaceRoute = useMatch("/workspaces/:entryId/*");
	return (
		<PageContent scroll={Boolean(workspaceRoute)}>
			<StatePanel
				framed
				icon={FolderX}
				heading="h1"
				title={t("notFound.title")}
				description={t("notFound.description")}
			>
				<Button render={<EnvironmentLink to="/workspaces" />} nativeButton={false}>
					<ArrowLeft />
					{t("workspaces.unknown.back")}
				</Button>
			</StatePanel>
		</PageContent>
	);
};

const EnvironmentRedirect: React.FC<{ to: string }> = ({ to }) => {
	const { search } = useLocation();
	return <Navigate replace to={{ pathname: to, search }} />;
};

const WorkspaceRoute: React.FC<{ view?: "overview" | "variables" | "credentials" }> = ({
	view = "overview",
}) => {
	const { entryId = "", projectName } = useParams();
	const { search } = useLocation();
	const { registry, workspace, overview, contextEntryId, available } = useWorkspace(entryId);
	const scrollStatus = view !== "credentials";

	if (registry.isLoading && !registry.data)
		return (
			<PageContent scroll={scrollStatus}>
				<WorkspaceLoading />
			</PageContent>
		);
	if (registry.error)
		return (
			<PageContent scroll={scrollStatus}>
				<WorkspaceRegistryError onRetry={() => void registry.mutate()} />
			</PageContent>
		);
	if (!workspace)
		return (
			<PageContent scroll={scrollStatus}>
				<UnknownWorkspace />
			</PageContent>
		);
	if (view === "credentials") return <GlobalVariables />;
	if (view === "overview" && (available || workspace.status === "uninitialized")) {
		return <WorkspaceOverview key={contextEntryId} workspace={workspace} />;
	}
	if (workspace.status === "uninitialized") {
		return <Navigate replace to={preserveEnvironment(workspacePath(contextEntryId), search)} />;
	}
	if (!available)
		return (
			<PageContent scroll>
				<WorkspaceStatusPage workspace={workspace} />
			</PageContent>
		);
	if (overview.error)
		return (
			<PageContent scroll>
				<WorkspaceLoadError workspace={workspace} onRetry={() => void overview.mutate()} />
			</PageContent>
		);
	if (!overview.data)
		return (
			<PageContent scroll>
				<WorkspaceLoading />
			</PageContent>
		);

	const projects = overview.data.projects ?? [];
	const project = projectName ? projects.find((item) => item.name === projectName) : undefined;
	if (projectName && !project)
		return <Navigate replace to={{ pathname: workspaceVariablesPath(contextEntryId), search }} />;

	return (
		<Overview
			key={contextEntryId}
			projects={projects}
			environments={overview.data.workspace?.environments}
			workspaceEntryId={contextEntryId}
			initialFocusPath={project ? `/${project.relativeDir.replace(/^\/+|\/+$/g, "")}` : undefined}
			readOnly={workspace.status === "identity-conflict"}
		/>
	);
};

const WorkspaceLoading: React.FC = () => {
	const { t } = useTranslation();
	return (
		<div className="flex w-full flex-col gap-4" role="status" aria-label={t("workspaces.loading")}>
			<Skeleton className="h-11 w-full rounded-lg" />
			<Skeleton className="h-64 w-full rounded-lg opacity-75" />
		</div>
	);
};

const WorkspaceRegistryError: React.FC<{ onRetry(): void }> = ({ onRetry }) => {
	const { t } = useTranslation();
	return (
		<StatePanel
			framed
			icon={AlertTriangle}
			heading="h1"
			title={t("workspaces.registryError.title")}
			description={t("workspaces.registryError.description")}
		>
			<Button variant="outline" onClick={onRetry}>
				<RefreshCw />
				{t("workspaces.retry")}
			</Button>
			<Button render={<EnvironmentLink to="/settings" />} nativeButton={false}>
				{t("workspaces.openSettings")}
			</Button>
		</StatePanel>
	);
};

const WorkspaceStatusPage: React.FC<{ workspace: WorkspaceRegistryEntry }> = ({ workspace }) => {
	const { t } = useTranslation();
	return (
		<>
			<PageHeader
				title={workspace.name}
				description={<code className="font-mono text-xs wrap-anywhere">{workspace.root}</code>}
			/>
			<StatePanel
				framed
				icon={FolderX}
				title={t(`workspaces.state.${workspace.status}.title`)}
				description={t(`workspaces.state.${workspace.status}.description`)}
			>
				<p className="w-full text-xs text-muted-foreground">{t("workspaces.forget.pageHint")}</p>
				{workspace.status === "missing" && <OpenWorkspace workspace={workspace} />}
				<Button
					render={<EnvironmentLink to="/workspaces" />}
					nativeButton={false}
					variant="outline"
				>
					<ArrowLeft />
					{t("workspaces.unknown.back")}
				</Button>
			</StatePanel>
		</>
	);
};

const WorkspaceLoadError: React.FC<{ workspace: WorkspaceRegistryEntry; onRetry(): void }> = ({
	workspace,
	onRetry,
}) => {
	const { t } = useTranslation();
	return (
		<StatePanel
			framed
			icon={AlertTriangle}
			heading="h1"
			title={t("workspaces.overviewError.title", { name: workspace.name })}
			description={t("workspaces.overviewError.description")}
		>
			<Button variant="outline" onClick={onRetry}>
				<RefreshCw />
				{t("workspaces.retry")}
			</Button>
		</StatePanel>
	);
};

const UnknownWorkspace: React.FC = () => {
	const { t } = useTranslation();
	return (
		<StatePanel
			framed
			icon={FolderX}
			heading="h1"
			title={t("workspaces.unknown.title")}
			description={t("workspaces.unknown.description")}
		>
			<Button render={<EnvironmentLink to="/workspaces" />} nativeButton={false} variant="outline">
				{t("workspaces.unknown.back")}
			</Button>
		</StatePanel>
	);
};

const credentialsRoute: RouteObject = {
	path: "credentials",
	handle: "shared-credentials",
	element: <GlobalVariables />,
};

export const routes: RouteObject[] = [
	{
		element: (
			<ErrorBoundary>
				<App />
			</ErrorBoundary>
		),
		children: [
			{ index: true, element: <EnvironmentRedirect to="/workspaces" /> },
			{ path: "workspaces", element: <WorkspaceHome /> },
			credentialsRoute,
			{
				path: "settings",
				children: [
					{ index: true, element: <EnvironmentRedirect to="/settings/general" /> },
					{ path: "general", element: <AccountSettings /> },
					credentialsRoute,
				],
			},
			{
				path: "workspaces/:entryId",
				children: [
					{ index: true, element: <WorkspaceRoute /> },
					{ ...credentialsRoute, element: <WorkspaceRoute view="credentials" /> },
					{
						path: "environment-variables/:projectName?",
						element: <WorkspaceRoute view="variables" />,
					},
				],
			},
			{ path: "*", element: <NotFoundRoute /> },
		],
	},
];
