import {
	ChevronDown,
	ChevronRight,
	Copy,
	Eye,
	EyeOff,
	Folder,
	FolderOpen,
	LockKeyhole,
	MoreHorizontal,
	Pencil,
	Plus,
	RefreshCw,
	SearchX,
	ShieldCheck,
	Trash2,
} from "lucide-react";
import { type RefObject, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import useSWR from "swr";
import {
	createSecret,
	deleteSecret,
	getSecretTree,
	revealSecret,
	secretTreeKey,
	updateSecret,
} from "@/api/secrets";
import {
	getProject,
	getSession,
	message,
	remoteProjectsKey,
	sessionKey,
	type SessionInfo,
} from "@/api/session";
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { DiscardDialog } from "@/components/ui/discard-dialog";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Field, FieldLabel } from "@/components/ui/field";
import { IconButton } from "@/components/ui/icon-button";
import { Input } from "@/components/ui/input";
import { ErrorNotice, PageToolbar, SearchInput, StatePanel } from "@/components/ui/page-layout";
import {
	Select,
	SelectContent,
	SelectGroup,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table";
import { useEnvironmentDirtyStore } from "@/features/environment-context/environment-dirty-store";
import { EnvironmentSelector } from "@/features/environment-context/EnvironmentSelector";
import { useToast } from "@/hooks/useToast";
import type { OverviewProject, SecretTreeEntry } from "@/types/api";

const KEY_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/;

interface ScopeNode {
	path: string;
	variables: SecretTreeEntry[];
}

interface WorkspaceSecretActions {
	read(scopePath: string, key: string, copy: boolean): void;
	edit(scopePath: string, key: string): void;
	remove(scopePath: string, key: string): void;
	addVariable(scopePath: string): void;
}

function projectSelector(scopePath: string): string | undefined {
	return scopePath === "/" ? undefined : scopePath;
}

function normalizeScopePath(relativeDir: string): string {
	const cleaned = relativeDir.trim().replace(/^\/+|\/+$/g, "");
	return cleaned ? `/${cleaned}` : "/";
}

export function WorkspaceSecrets({
	workspaceEntryId,
	environment,
	environments,
	projectId,
	projects,
	initialFocusPath,
	readOnly,
}: {
	workspaceEntryId: string;
	environment: string;
	environments: readonly string[];
	projectId: string;
	projects: OverviewProject[];
	initialFocusPath?: string;
	readOnly?: boolean;
}) {
	const { t } = useTranslation();
	const session = useSWR(sessionKey, getSession, {
		refreshInterval: (data) =>
			data?.login?.status === "waiting" || data?.sharedCredentials?.status === "preparing"
				? 2000
				: 0,
	});
	const account = session.data?.session;

	if (session.error) {
		return (
			<ErrorNotice
				action={
					<Button variant="outline" size="sm" onClick={() => void session.mutate()}>
						<RefreshCw />
						{t("secrets.retry")}
					</Button>
				}
			>
				{message(session.error)}
			</ErrorNotice>
		);
	}
	if (session.isLoading) {
		return (
			<div
				role="status"
				aria-label={t("session.loading")}
				className="flex min-h-0 flex-1 flex-col gap-4"
			>
				<Skeleton className="h-20" />
				<Skeleton className="min-h-0 flex-1" />
			</div>
		);
	}
	if (!account?.loggedIn) {
		return (
			<StatePanel
				framed
				icon={LockKeyhole}
				title={t("session.signedOut")}
				description={t("secrets.loginRequired")}
			>
				<Button render={<Link to="/settings" />} nativeButton={false}>
					{t("session.login")}
				</Button>
			</StatePanel>
		);
	}

	return (
		<WorkspaceSecretsBrowser
			key={JSON.stringify([
				workspaceEntryId,
				projectId,
				account.siteUrl,
				account.userId,
				account.organizationId,
				account.expiresAt,
			])}
			account={account}
			workspaceEntryId={workspaceEntryId}
			environment={environment}
			environments={environments}
			projectId={projectId}
			projects={projects}
			initialFocusPath={initialFocusPath}
			readOnly={readOnly}
		/>
	);
}

function WorkspaceSecretsBrowser({
	account,
	workspaceEntryId,
	environment,
	environments,
	projectId,
	projects,
	initialFocusPath,
	readOnly,
}: {
	account: SessionInfo;
	workspaceEntryId: string;
	environment: string;
	environments: readonly string[];
	projectId: string;
	projects: OverviewProject[];
	initialFocusPath?: string;
	readOnly?: boolean;
}) {
	const { t } = useTranslation();
	const toast = useToast();
	const [search, setSearch] = useState("");
	const [expanded, setExpanded] = useState<Record<string, boolean>>({});
	const [revealed, setRevealed] = useState<Record<string, string>>({});
	const [loadingSecret, setLoadingSecret] = useState("");
	const [editor, setEditor] = useState<{
		path: string;
		key: string;
		value: string;
		existing: boolean;
	} | null>(null);
	const [deleting, setDeleting] = useState<{ path: string; key: string } | null>(null);
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	const [showValue, setShowValue] = useState(false);
	const [discard, setDiscard] = useState(false);
	const epoch = useRef(0);
	const pending = useRef(false);
	const actionTrigger = useRef<HTMLButtonElement | null>(null);

	const tree = useSWR(
		secretTreeKey(workspaceEntryId, environment),
		() => getSecretTree(workspaceEntryId, environment),
		{ keepPreviousData: true },
	);
	const remoteProject = useSWR(projectId ? remoteProjectsKey(account, projectId) : null, () =>
		getProject(projectId),
	);
	const projectLabel = remoteProject.data?.name || projectId;

	const dirty = Boolean(editor && (editor.value || (!editor.existing && editor.key)));
	useEffect(() => {
		epoch.current++;
		setRevealed({});
		setLoadingSecret("");
		setEditor(null);
		setDeleting(null);
		setError("");
		setSearch("");
		setShowValue(false);
		setDiscard(false);
		return () => {
			epoch.current++;
		};
	}, [environment]);

	const dirtyOwner = useId();
	const setDirty = useEnvironmentDirtyStore((state) => state.setDirty);
	const clearOwner = useEnvironmentDirtyStore((state) => state.clearOwner);
	useEffect(() => {
		setDirty(dirtyOwner, dirty, () => setEditor(null));
		return () => clearOwner(dirtyOwner);
	}, [dirty, dirtyOwner, setDirty, clearOwner]);

	const scopeMap = new Map<string, SecretTreeEntry[]>();
	for (const scope of tree.data?.scopes ?? []) {
		scopeMap.set(scope.path, scope.variables);
	}
	const childPathSet = new Set<string>();
	for (const project of projects) {
		const path = normalizeScopePath(project.relativeDir || project.name);
		if (path !== "/") childPathSet.add(path);
	}
	for (const scope of tree.data?.scopes ?? []) {
		if (scope.path !== "/") childPathSet.add(scope.path);
	}
	const childPaths = Array.from(childPathSet).sort((a, b) => a.localeCompare(b));
	const allScopePaths = ["/", ...childPaths];
	const rootNode: ScopeNode = { path: "/", variables: scopeMap.get("/") ?? [] };
	const childNodes: ScopeNode[] = childPaths.map((path) => ({
		path,
		variables: scopeMap.get(path) ?? [],
	}));

	const term = search.trim().toLocaleLowerCase();
	const searching = term.length > 0;
	const matches: ScopeNode[] = [rootNode, ...childNodes]
		.map((node) => {
			const display = node.path === "/" ? t("global.rootFolder") : node.path.slice(1);
			const pathMatches =
				node.path.toLocaleLowerCase().includes(term) || display.toLocaleLowerCase().includes(term);
			return {
				path: node.path,
				variables: pathMatches
					? node.variables
					: node.variables.filter((variable) => variable.key.toLocaleLowerCase().includes(term)),
			};
		})
		.filter((node) => {
			const display = node.path === "/" ? t("global.rootFolder") : node.path.slice(1);
			return (
				node.variables.length > 0 ||
				node.path.toLocaleLowerCase().includes(term) ||
				display.toLocaleLowerCase().includes(term)
			);
		});

	async function runAction(fn: () => Promise<void>) {
		if (pending.current) return;
		pending.current = true;
		setBusy(true);
		setError("");
		const current = epoch.current;
		try {
			await fn();
		} catch (e) {
			if (current === epoch.current) setError(message(e));
		} finally {
			pending.current = false;
			setBusy(false);
		}
	}

	async function refresh() {
		setRevealed({});
		setError("");
		await tree.mutate();
	}

	async function read(scopePath: string, key: string, copy: boolean) {
		const identity = `${environment}:${scopePath}:${key}`;
		if (!copy && revealed[identity] !== undefined) {
			setRevealed((current) => {
				const next = { ...current };
				delete next[identity];
				return next;
			});
			return;
		}
		if (pending.current) return;
		pending.current = true;
		setBusy(true);
		setLoadingSecret(identity);
		setError("");
		const current = epoch.current;
		try {
			const { value } = await revealSecret(
				workspaceEntryId,
				environment,
				projectSelector(scopePath),
				key,
			);
			if (current !== epoch.current) return;
			if (copy) {
				await navigator.clipboard.writeText(value);
				toast.success(t("global.copied"));
			} else {
				setRevealed((values) => ({ ...values, [identity]: value }));
			}
		} catch (e) {
			if (current === epoch.current) setError(message(e));
		} finally {
			pending.current = false;
			setBusy(false);
			setLoadingSecret("");
		}
	}

	function openEditor(scopePath: string, key = "", existing = false) {
		setError("");
		setShowValue(false);
		setEditor({ path: scopePath, key, value: "", existing });
	}

	function closeEditor() {
		if (busy) return;
		if (dirty) setDiscard(true);
		else {
			setEditor(null);
			setError("");
		}
	}

	function expansionKey(scopePath: string) {
		return JSON.stringify([environment, searching ? "search" : "tree", scopePath]);
	}

	function defaultExpanded(scopePath: string) {
		return (
			searching ||
			scopePath === "/" ||
			(Boolean(initialFocusPath) && scopePath === initialFocusPath)
		);
	}

	function isExpanded(scopePath: string) {
		return expanded[expansionKey(scopePath)] ?? defaultExpanded(scopePath);
	}

	function toggle(scopePath: string) {
		const key = expansionKey(scopePath);
		setExpanded((current) => ({
			...current,
			[key]: !(current[key] ?? defaultExpanded(scopePath)),
		}));
	}

	function expandPath(scopePath: string) {
		setExpanded((current) => ({
			...current,
			[JSON.stringify([environment, "tree", "/"])]: true,
			[JSON.stringify([environment, "tree", scopePath])]: true,
		}));
	}

	const editing = editor !== null || deleting !== null;
	const unavailable = busy || editing;
	const actions: WorkspaceSecretActions = {
		read: (scopePath, key, copy) => {
			void read(scopePath, key, copy);
		},
		edit: (scopePath, key) => openEditor(scopePath, key, true),
		remove: (scopePath, key) => {
			setError("");
			setDeleting({ path: scopePath, key });
		},
		addVariable: (scopePath) => openEditor(scopePath),
	};

	const scopeLabels = Object.fromEntries(
		allScopePaths.map((path) => [
			path,
			path === "/" ? `${t("global.rootFolder")} (/)` : path.slice(1),
		]),
	);

	return (
		<>
			<div className="flex min-h-0 flex-1 flex-col gap-4">
				<PageToolbar className="shrink-0">
					<EnvironmentSelector environments={environments} disabled={unavailable} />
					<div className="min-w-40 max-w-sm flex-1">
						<SearchInput
							aria-label={t("global.searchAll")}
							placeholder={t("global.searchAll")}
							value={search}
							onChange={(event) => setSearch(event.target.value)}
							disabled={editing}
						/>
					</div>
					<div className="ms-auto flex flex-wrap items-center gap-2">
						<IconButton
							label={t("global.refresh")}
							disabled={unavailable || tree.isLoading}
							onClick={() => void refresh()}
						>
							{tree.isValidating ? <Spinner /> : <RefreshCw />}
						</IconButton>
						<Button
							disabled={
								readOnly || unavailable || Boolean(tree.error) || (tree.isLoading && !tree.data)
							}
							onClick={(event) => {
								actionTrigger.current = event.currentTarget;
								openEditor("/");
							}}
						>
							<Plus />
							{t("global.add")}
						</Button>
					</div>
				</PageToolbar>
				{((error && !editing) || tree.error) && (
					<ErrorNotice
						action={
							tree.error ? (
								<Button variant="outline" size="sm" onClick={() => void tree.mutate()}>
									<RefreshCw />
									{t("secrets.retry")}
								</Button>
							) : undefined
						}
					>
						{error || message(tree.error)}
					</ErrorNotice>
				)}
				<Table
					containerClassName="rounded-lg border border-border bg-card"
					className="min-w-[32rem] table-fixed"
				>
					<colgroup>
						<col className="w-1/2" />
						<col />
						<col className="w-28" />
					</colgroup>
					<TableHeader className="sticky top-0 z-10 bg-card">
						<TableRow>
							<TableHead className="px-4">{t("global.name")}</TableHead>
							<TableHead className="px-4">{t("global.value")}</TableHead>
							<TableHead className="px-4 text-right">{t("global.actions")}</TableHead>
						</TableRow>
					</TableHeader>
					<TableBody>
						{tree.isLoading && !tree.data ? (
							<TableRow>
								<TableCell colSpan={3}>
									<span
										role="status"
										className="flex items-center gap-2 py-4 text-sm text-muted-foreground"
									>
										<Spinner />
										{t("session.loading")}
									</span>
								</TableCell>
							</TableRow>
						) : searching ? (
							matches.length > 0 ? (
								matches.map((node) => (
									<ScopeGroup
										key={`${environment}:search:${node.path}`}
										node={node}
										depth={0}
										loaded={Boolean(tree.data)}
										environment={environment}
										expanded={isExpanded(node.path)}
										toggle={toggle}
										actions={actions}
										revealed={revealed}
										loadingSecret={loadingSecret}
										disabled={unavailable}
										readOnly={readOnly}
										actionTrigger={actionTrigger}
									/>
								))
							) : (
								<TableRow>
									<TableCell colSpan={3}>
										<StatePanel icon={SearchX} title={t("global.noMatches")}>
											<Button variant="outline" onClick={() => setSearch("")}>
												{t("workspaces.home.clearSearch")}
											</Button>
										</StatePanel>
									</TableCell>
								</TableRow>
							)
						) : (
							<ScopeGroup
								key={`${environment}:tree:/`}
								node={rootNode}
								childrenNodes={childNodes}
								depth={0}
								loaded={Boolean(tree.data)}
								environment={environment}
								expanded={isExpanded("/")}
								isChildExpanded={isExpanded}
								toggle={toggle}
								actions={actions}
								revealed={revealed}
								loadingSecret={loadingSecret}
								disabled={unavailable}
								readOnly={readOnly}
								actionTrigger={actionTrigger}
							/>
						)}
					</TableBody>
				</Table>
				{projectLabel && (
					<p className="shrink-0 text-xs text-muted-foreground">
						{t("global.project")} · <span className="font-mono">{projectLabel}</span>
					</p>
				)}
			</div>

			<Dialog
				open={editor !== null}
				onOpenChange={(open) => {
					if (!open) closeEditor();
				}}
			>
				<DialogContent
					showCloseButton={!busy}
					finalFocus={() => {
						const el = actionTrigger.current;
						actionTrigger.current = null;
						return el?.isConnected ? el : true;
					}}
				>
					<DialogHeader>
						<DialogTitle>{editor?.existing ? t("global.edit") : t("global.add")}</DialogTitle>
						<DialogDescription>
							{projectLabel} · {environment} · {editor?.path ?? "/"}
						</DialogDescription>
					</DialogHeader>
					<form
						className="flex flex-col gap-5"
						onSubmit={(event) => {
							event.preventDefault();
							const trimmedKey = editor?.key.trim() ?? "";
							if (!editor || !trimmedKey) return;
							if (!editor.existing && !KEY_PATTERN.test(trimmedKey)) {
								setError(t("secrets.invalidKey"));
								return;
							}
							const targetPath = editor.path;
							const targetValue = editor.value;
							const isExisting = editor.existing;
							void runAction(async () => {
								if (isExisting) {
									await updateSecret(
										workspaceEntryId,
										environment,
										projectSelector(targetPath),
										trimmedKey,
										targetValue,
									);
								} else {
									await createSecret(
										workspaceEntryId,
										environment,
										projectSelector(targetPath),
										trimmedKey,
										targetValue,
									);
								}
								expandPath(targetPath);
								setRevealed({});
								setEditor(null);
								toast.success(t("global.saved"));
								void tree.mutate().catch(() => {});
							});
						}}
					>
						{editor && !editor.existing && (
							<Field>
								<FieldLabel htmlFor="workspace-secret-scope">{t("secrets.scope")}</FieldLabel>
								<Select
									items={scopeLabels}
									value={editor.path}
									disabled={busy}
									onValueChange={(value) => {
										if (value)
											setEditor((current) => (current ? { ...current, path: value } : current));
									}}
								>
									<SelectTrigger id="workspace-secret-scope" className="w-full font-mono text-xs">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										<SelectGroup>
											{allScopePaths.map((path) => (
												<SelectItem key={path} value={path} className="font-mono text-xs">
													{scopeLabels[path]}
												</SelectItem>
											))}
										</SelectGroup>
									</SelectContent>
								</Select>
							</Field>
						)}
						<Field>
							<FieldLabel htmlFor="workspace-secret-key">{t("global.key")}</FieldLabel>
							<Input
								id="workspace-secret-key"
								className="font-mono"
								autoComplete="off"
								value={editor?.key ?? ""}
								readOnly={editor?.existing}
								disabled={busy}
								onChange={(event) =>
									setEditor((current) =>
										current ? { ...current, key: event.target.value } : current,
									)
								}
							/>
						</Field>
						<Field>
							<div className="flex items-center justify-between">
								<FieldLabel htmlFor="workspace-secret-value">
									{editor?.existing ? t("global.newValue") : t("global.value")}
								</FieldLabel>
								<IconButton
									label={t(showValue ? "global.hide" : "global.reveal")}
									onClick={() => setShowValue(!showValue)}
								>
									{showValue ? <EyeOff /> : <Eye />}
								</IconButton>
							</div>
							<Input
								id="workspace-secret-value"
								type={showValue ? "text" : "password"}
								autoComplete="new-password"
								className="font-mono"
								value={editor?.value ?? ""}
								disabled={busy}
								onChange={(event) =>
									setEditor((current) =>
										current ? { ...current, value: event.target.value } : current,
									)
								}
							/>
						</Field>
						<p className="text-xs text-muted-foreground">{t("secrets.editorDescription")}</p>
						{error && <ErrorNotice>{error}</ErrorNotice>}
						<DialogFooter>
							<Button variant="outline" disabled={busy} onClick={closeEditor}>
								{t("form.cancel")}
							</Button>
							<Button type="submit" disabled={busy || !editor?.key.trim()}>
								{busy ? <Spinner /> : <ShieldCheck />}
								{t("global.saveRemote")}
							</Button>
						</DialogFooter>
					</form>
				</DialogContent>
			</Dialog>

			<AlertDialog
				open={deleting !== null}
				onOpenChange={(open) => {
					if (!open && !busy) setDeleting(null);
				}}
			>
				<AlertDialogContent
					finalFocus={() => {
						const el = actionTrigger.current;
						actionTrigger.current = null;
						return el?.isConnected ? el : true;
					}}
				>
					<AlertDialogHeader>
						<AlertDialogTitle>{t("global.delete")}</AlertDialogTitle>
						<AlertDialogDescription>
							{t("global.deleteHint", {
								key: deleting?.key ?? "",
								project: projectLabel,
								environment,
								path: deleting?.path ?? "/",
							})}
						</AlertDialogDescription>
					</AlertDialogHeader>
					{error && <ErrorNotice>{error}</ErrorNotice>}
					<AlertDialogFooter>
						<AlertDialogCancel disabled={busy}>{t("form.cancel")}</AlertDialogCancel>
						<Button
							variant="destructive"
							disabled={busy}
							onClick={() =>
								void runAction(async () => {
									if (!deleting) return;
									await deleteSecret(
										workspaceEntryId,
										environment,
										projectSelector(deleting.path),
										deleting.key,
									);
									setRevealed({});
									setDeleting(null);
									toast.success(t("secrets.deleted"));
									void tree.mutate().catch(() => {});
								})
							}
						>
							{busy ? <Spinner /> : <Trash2 />}
							{t("global.delete")}
						</Button>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>

			<DiscardDialog
				open={discard}
				onOpenChange={setDiscard}
				onDiscard={() => {
					setEditor(null);
					setError("");
					setDiscard(false);
				}}
			/>
		</>
	);
}

function ScopeGroup({
	node,
	childrenNodes = [],
	depth,
	loaded,
	environment,
	expanded,
	isChildExpanded,
	toggle,
	actions,
	revealed,
	loadingSecret,
	disabled,
	readOnly,
	actionTrigger,
}: {
	node: ScopeNode;
	childrenNodes?: ScopeNode[];
	depth: number;
	loaded: boolean;
	environment: string;
	expanded: boolean;
	isChildExpanded?(path: string): boolean;
	toggle(path: string): void;
	actions: WorkspaceSecretActions;
	revealed: Record<string, string>;
	loadingSecret: string;
	disabled: boolean;
	readOnly?: boolean;
	actionTrigger: RefObject<HTMLButtonElement | null>;
}) {
	const { t } = useTranslation();
	const name = node.path === "/" ? t("global.rootFolder") : node.path.slice(1);
	const showCount = loaded && (expanded || node.variables.length > 0);
	return (
		<>
			<TableRow className="bg-muted/40">
				<TableCell colSpan={3} className="p-0">
					<div className="flex items-center gap-2 pr-3">
						<Button
							variant="ghost"
							className="h-auto min-h-11 min-w-0 flex-1 justify-start rounded-none py-2 text-left"
							style={{ paddingLeft: 16 + depth * 20 }}
							aria-expanded={expanded}
							aria-label={t(expanded ? "global.collapseFolder" : "global.expandFolder", { name })}
							disabled={disabled}
							onClick={() => toggle(node.path)}
						>
							{expanded ? <ChevronDown /> : <ChevronRight />}
							{expanded ? (
								<FolderOpen className="text-muted-foreground" aria-hidden="true" />
							) : (
								<Folder className="text-muted-foreground" aria-hidden="true" />
							)}
							<span className="truncate" title={node.path}>
								{name}
							</span>
							{showCount && (
								<span className="shrink-0 text-xs font-normal text-muted-foreground">
									{t("global.count", { count: node.variables.length })}
								</span>
							)}
						</Button>
						<DropdownMenu>
							<DropdownMenuTrigger
								render={
									<Button
										variant="ghost"
										size="icon"
										disabled={readOnly || disabled}
										aria-label={t("global.folderActions", { path: node.path })}
										onPointerDown={(event) => {
											actionTrigger.current = event.currentTarget;
										}}
										onFocus={(event) => {
											actionTrigger.current = event.currentTarget;
										}}
									/>
								}
							>
								<MoreHorizontal />
							</DropdownMenuTrigger>
							<DropdownMenuContent align="end">
								<DropdownMenuGroup>
									<DropdownMenuItem onClick={() => actions.addVariable(node.path)}>
										<Plus />
										{t("global.add")}
									</DropdownMenuItem>
								</DropdownMenuGroup>
							</DropdownMenuContent>
						</DropdownMenu>
					</div>
				</TableCell>
			</TableRow>
			{expanded && (
				<>
					{node.variables.map((variable) => {
						const identity = `${environment}:${node.path}:${variable.key}`;
						const value = revealed[identity];
						const rowBusy = loadingSecret === identity;
						return (
							<TableRow key={`${node.path}:${variable.key}`}>
								<TableCell className="py-3 pr-4" style={{ paddingLeft: 60 + (depth + 1) * 20 }}>
									<code className="break-all">{variable.key}</code>
									{variable.description && (
										<p className="mt-1 whitespace-pre-wrap text-xs text-muted-foreground">
											{variable.description}
										</p>
									)}
								</TableCell>
								<TableCell className="break-all px-4 py-3 font-mono text-xs text-muted-foreground">
									{value === undefined ? "••••••••" : value || t("secrets.emptyValue")}
								</TableCell>
								<TableCell className="px-4 py-3">
									<div className="flex justify-end gap-1">
										<IconButton
											label={t(value === undefined ? "global.reveal" : "global.hide")}
											disabled={disabled}
											onClick={() => actions.read(node.path, variable.key, false)}
										>
											{rowBusy ? <Spinner /> : value === undefined ? <Eye /> : <EyeOff />}
										</IconButton>
										<IconButton
											label={t("global.copy")}
											disabled={disabled}
											onClick={() => actions.read(node.path, variable.key, true)}
										>
											<Copy />
										</IconButton>
										<DropdownMenu>
											<DropdownMenuTrigger
												render={
													<Button
														variant="ghost"
														size="icon"
														disabled={readOnly || disabled}
														aria-label={t("global.more", { key: variable.key })}
														onPointerDown={(event) => {
															actionTrigger.current = event.currentTarget;
														}}
														onFocus={(event) => {
															actionTrigger.current = event.currentTarget;
														}}
													/>
												}
											>
												<MoreHorizontal />
											</DropdownMenuTrigger>
											<DropdownMenuContent align="end">
												<DropdownMenuGroup>
													<DropdownMenuItem onClick={() => actions.edit(node.path, variable.key)}>
														<Pencil />
														{t("global.edit")}
													</DropdownMenuItem>
												</DropdownMenuGroup>
												<DropdownMenuSeparator />
												<DropdownMenuGroup>
													<DropdownMenuItem
														variant="destructive"
														onClick={() => actions.remove(node.path, variable.key)}
													>
														<Trash2 />
														{t("global.delete")}
													</DropdownMenuItem>
												</DropdownMenuGroup>
											</DropdownMenuContent>
										</DropdownMenu>
									</div>
								</TableCell>
							</TableRow>
						);
					})}
					{childrenNodes.map((child) => (
						<ScopeGroup
							key={child.path}
							node={child}
							depth={depth + 1}
							loaded={loaded}
							environment={environment}
							expanded={isChildExpanded?.(child.path) ?? false}
							toggle={toggle}
							actions={actions}
							revealed={revealed}
							loadingSecret={loadingSecret}
							disabled={disabled}
							readOnly={readOnly}
							actionTrigger={actionTrigger}
						/>
					))}
					{node.variables.length === 0 && childrenNodes.length === 0 && (
						<TableRow>
							<TableCell
								colSpan={3}
								className="py-5 text-sm text-muted-foreground"
								style={{ paddingLeft: 64 + depth * 20 }}
							>
								{t("global.empty")}
							</TableCell>
						</TableRow>
					)}
				</>
			)}
		</>
	);
}
