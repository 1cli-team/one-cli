import { useEnvironmentDirtyStore } from "@/features/environment-context/environment-dirty-store";
import { MoreHorizontal, SearchX } from "lucide-react";
import { IconButton } from "@/components/ui/icon-button";
import { ErrorNotice, PageToolbar, SearchInput, StatePanel } from "@/components/ui/page-layout";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { getSession, sessionKey } from "@/api/session";
import {
	Copy,
	Eye,
	EyeOff,
	KeyRound,
	Pencil,
	Plus,
	RefreshCw,
	ShieldCheck,
	Trash2,
} from "lucide-react";
import type React from "react";
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import useSWR from "swr";
import {
	createSecret,
	deleteSecret,
	listSecrets,
	revealSecret,
	secretsKey,
	updateSecret,
} from "@/api/secrets";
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
import { Empty, EmptyDescription, EmptyHeader } from "@/components/ui/empty";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
	Select,
	SelectContent,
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
import { useToast } from "@/hooks/useToast";
import type { HttpError, OverviewProject } from "@/types/api";

interface SecretEditorState {
	mode: "create" | "edit";
	key: string;
	value: string;
	originalValue?: string;
}

const WORKSPACE_SECRET_SCOPE = "__workspace_secret_scope__";

export const SecretsManager: React.FC<{
	workspaceEntryId: string;
	environment: string;
	projects?: OverviewProject[];
	fixedProject?: string;
	variant?: "standalone" | "embedded";
	readOnly?: boolean;
	toolbarStart?: React.ReactNode;
}> = ({
	workspaceEntryId,
	environment,
	projects = [],
	fixedProject,
	variant = "standalone",
	readOnly,
	toolbarStart,
}) => {
	const { t } = useTranslation();
	const toast = useToast();
	const [selectedProject, setSelectedProject] = useState("");
	const project = fixedProject ?? selectedProject;
	const session = useSWR(sessionKey, getSession, {
		refreshInterval: (data) =>
			data?.login?.status === "waiting" || data?.sharedCredentials?.status === "preparing"
				? 2000
				: 0,
	});
	const requestEpoch = useRef(0);
	const savingRef = useRef(false);
	const prevSessionIdentity = useRef<string | undefined>(undefined);
	const actionTrigger = useRef<HTMLButtonElement | null>(null);
	const [revealed, setRevealed] = useState<Record<string, string>>({});
	const [loadingKey, setLoadingKey] = useState("");
	const [editor, setEditor] = useState<SecretEditorState | null>(null);
	const [deleteKey, setDeleteKey] = useState("");
	const [deleteConfirmation, setDeleteConfirmation] = useState("");
	const [saving, setSaving] = useState(false);
	const [retrying, setRetrying] = useState(false);
	const [recoveryError, setRecoveryError] = useState("");
	const [search, setSearch] = useState("");
	const [editorError, setEditorError] = useState("");
	const key = secretsKey(workspaceEntryId, environment, project || undefined);
	const result = useSWR(
		key,
		() => listSecrets(workspaceEntryId, environment, project || undefined),
		{ revalidateIfStale: false, keepPreviousData: true },
	);
	const listError = result.error as HttpError | undefined;
	const needsInitialization = listError?.code === "INFISICAL_NOT_CONFIGURED";
	const showLoading = result.isLoading && !result.data;
	const showError = !result.isLoading && Boolean(listError);
	const refreshing = result.isLoading && !!result.data;
	const showEmpty = !showLoading && !showError && result.data?.keys.length === 0;
	const searchQuery = search.trim().toLowerCase();
	const keys = result.data?.keys ?? [];
	const visibleKeys = searchQuery
		? keys.filter((secretKey) => secretKey.toLowerCase().includes(searchQuery))
		: keys;

	useEffect(() => {
		requestEpoch.current++;
		setRevealed({});
		setEditor(null);
		setDeleteKey("");
		setDeleteConfirmation("");
		setRecoveryError("");
		setSearch("");
		setEditorError("");
		return () => {
			requestEpoch.current++;
		};
	}, [environment, project, workspaceEntryId]);

	const sessionIdentity = session.data
		? `${session.data.session.loggedIn}:${session.data.session.userId ?? ""}`
		: undefined;
	useEffect(() => {
		if (sessionIdentity === undefined) return;
		const previous = prevSessionIdentity.current;
		prevSessionIdentity.current = sessionIdentity;
		// Only reset and revalidate when switching accounts or signing in/out after
		// initial load; initial session hydration should not wipe user input.
		if (previous === undefined || previous === sessionIdentity) return;
		requestEpoch.current++;
		setRevealed({});
		setEditor(null);
		setDeleteKey("");
		setDeleteConfirmation("");
		setEditorError("");
		void result.mutate();
	}, [sessionIdentity, result.mutate]);

	async function retryList() {
		if (retrying) return;
		setRetrying(true);
		setRecoveryError("");
		try {
			await result.mutate();
		} catch (error) {
			const failure = error as HttpError;
			setRecoveryError(failure.message || String(error));
		} finally {
			setRetrying(false);
		}
	}

	async function toggleReveal(secretKey: string) {
		const epoch = requestEpoch.current;
		if (revealed[`${key}:${secretKey}`] !== undefined) {
			setRevealed((current) => {
				const next = { ...current };
				delete next[`${key}:${secretKey}`];
				return next;
			});
			return;
		}
		setLoadingKey(secretKey);
		try {
			const secret = await revealSecret(
				workspaceEntryId,
				environment,
				project || undefined,
				secretKey,
			);
			if (epoch === requestEpoch.current)
				setRevealed((current) => ({ ...current, [`${key}:${secretKey}`]: secret.value }));
		} catch (error) {
			showSecretError(toast, t("secrets.revealFailed"), error);
		} finally {
			setLoadingKey("");
		}
	}

	async function editSecret(secretKey: string) {
		const epoch = requestEpoch.current;
		setLoadingKey(secretKey);
		try {
			const secret = await revealSecret(
				workspaceEntryId,
				environment,
				project || undefined,
				secretKey,
			);
			if (epoch === requestEpoch.current) {
				setEditorError("");
				setEditor({
					mode: "edit",
					key: secretKey,
					value: secret.value,
					originalValue: secret.value,
				});
			}
		} catch (error) {
			showSecretError(toast, t("secrets.revealFailed"), error);
		} finally {
			setLoadingKey("");
		}
	}

	async function saveEditor() {
		if (!editor || !editor.key.trim() || savingRef.current || readOnly) return;
		if (needsInitialization) {
			setEditorError(t("secrets.notConfiguredHint"));
			return;
		}
		if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(editor.key.trim())) {
			setEditorError(t("secrets.invalidKey"));
			return;
		}
		savingRef.current = true;
		setSaving(true);
		setEditorError("");
		const mode = editor.mode;
		const trimmedKey = editor.key.trim();
		const targetKey = mode === "create" ? trimmedKey : editor.key;
		try {
			if (mode === "create") {
				await createSecret(
					workspaceEntryId,
					environment,
					project || undefined,
					trimmedKey,
					editor.value,
				);
			} else {
				await updateSecret(
					workspaceEntryId,
					environment,
					project || undefined,
					editor.key,
					editor.value,
				);
			}
		} catch (error) {
			setEditorError((error as HttpError).message || t("secrets.saveFailed"));
			savingRef.current = false;
			setSaving(false);
			return;
		}
		savingRef.current = false;
		setSaving(false);
		setRevealed((current) => {
			const next = { ...current };
			delete next[`${key}:${targetKey}`];
			return next;
		});
		setEditor(null);
		toast.success(t(mode === "create" ? "secrets.created" : "secrets.updated"));
		void result.mutate();
	}

	async function confirmDelete() {
		if (!deleteKey || deleteConfirmation !== deleteKey || savingRef.current || readOnly) return;
		savingRef.current = true;
		setSaving(true);
		const targetKey = deleteKey;
		try {
			await deleteSecret(workspaceEntryId, environment, project || undefined, targetKey);
		} catch (error) {
			showSecretError(toast, t("secrets.deleteFailed"), error);
			savingRef.current = false;
			setSaving(false);
			return;
		}
		savingRef.current = false;
		setSaving(false);
		setRevealed((current) => {
			const next = { ...current };
			delete next[`${key}:${targetKey}`];
			return next;
		});
		setDeleteKey("");
		setDeleteConfirmation("");
		toast.success(t("secrets.deleted"));
		void result.mutate();
	}

	const handleCloseEditor = useCallback(() => {
		if (!savingRef.current) setEditor(null);
	}, []);

	const titleId = useId();
	const searchLabel = t(variant === "embedded" ? "global.search" : "secrets.search");
	return (
		<section aria-labelledby={titleId} className="flex min-h-0 flex-col gap-4">
			<header
				className={
					variant === "embedded" ? "sr-only" : "flex shrink-0 items-start justify-between gap-4"
				}
			>
				<div className="flex min-w-0 flex-col gap-1">
					<h2 id={titleId} className="text-lg font-medium">
						{t("secrets.title")}
					</h2>
					{result.data && variant === "standalone" && (
						<p className="text-xs text-muted-foreground" aria-live="polite">
							{t("global.count", { count: visibleKeys.length })}
						</p>
					)}
					{variant === "standalone" && (
						<p className="text-sm text-muted-foreground">{t("secrets.scopeHint")}</p>
					)}
				</div>
			</header>
			<PageToolbar>
				{toolbarStart}
				<div className="min-w-40 max-w-xs flex-1">
					<SearchInput
						groupClassName="h-9"
						value={search}
						onChange={(e) => setSearch(e.target.value)}
						aria-label={searchLabel}
						placeholder={searchLabel}
					/>
				</div>
				<div className="ms-auto flex flex-wrap items-center gap-2">
					{result.data && variant === "embedded" && (
						<span className="text-xs text-muted-foreground" aria-live="polite">
							{t("global.count", { count: visibleKeys.length })}
						</span>
					)}
					{fixedProject === undefined && (
						<Select
							value={selectedProject || WORKSPACE_SECRET_SCOPE}
							onValueChange={(scope) =>
								setSelectedProject(scope === WORKSPACE_SECRET_SCOPE ? "" : scope)
							}
						>
							<SelectTrigger aria-label={t("secrets.scope")} className="w-48">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value={WORKSPACE_SECRET_SCOPE}>
									{t("secrets.workspaceScope")}
								</SelectItem>
								{projects.map((item) => (
									<SelectItem key={item.name} value={item.name}>
										{item.name}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					)}
					<IconButton
						label={t("global.refresh")}
						disabled={retrying || result.isLoading}
						onClick={() => void retryList()}
					>
						{retrying ? <Spinner /> : <RefreshCw />}
					</IconButton>
					<Button
						className="h-9"
						onClick={() => {
							setEditorError("");
							actionTrigger.current = null;
							setEditor({ mode: "create", key: "", value: "" });
						}}
						disabled={readOnly || showError || result.isLoading}
					>
						<Plus />
						{t(variant === "embedded" ? "global.add" : "secrets.add")}
					</Button>
				</div>
			</PageToolbar>
			<div className="relative flex min-h-0 flex-col" aria-busy={result.isLoading}>
				<div inert={refreshing} className="flex min-h-0 flex-col">
					{showLoading && <SecretListLoading />}
					{showError && listError ? (
						<StatePanel
							className="rounded-lg border border-border bg-card"
							icon={KeyRound}
							title={t(needsInitialization ? "secrets.notConfiguredTitle" : "secrets.loadError")}
							description={
								needsInitialization
									? t("secrets.notConfiguredHint")
									: recoveryError || listError.message
							}
						>
							{recoveryError && needsInitialization ? (
								<ErrorNotice>{recoveryError}</ErrorNotice>
							) : null}
							<Button variant="outline" disabled={retrying} onClick={() => void retryList()}>
								{retrying ? <Spinner /> : <RefreshCw />}
								{t("secrets.retry")}
							</Button>
						</StatePanel>
					) : null}
					{showEmpty ? (
						<Empty className="min-h-36 rounded-lg border border-border bg-card">
							<EmptyHeader>
								<EmptyDescription>{t("secrets.empty")}</EmptyDescription>
							</EmptyHeader>
						</Empty>
					) : null}
					{!showLoading && !showError && result.data && result.data.keys.length > 0 ? (
						<>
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
										<TableHead className="px-4">{t("global.key")}</TableHead>
										<TableHead className="px-4">{t("global.value")}</TableHead>
										<TableHead className="px-4 text-right">{t("secrets.actions")}</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{visibleKeys.map((secretKey) => {
										const value = refreshing ? undefined : revealed[`${key}:${secretKey}`];
										const busy = loadingKey === secretKey;
										return (
											<TableRow key={secretKey}>
												<TableCell className="break-all px-4 py-3 font-mono text-sm">
													{secretKey}
												</TableCell>
												<TableCell className="min-w-0 px-4 py-3">
													<code className="block truncate text-xs text-muted-foreground">
														{value === undefined
															? "••••••••••••"
															: value || t("secrets.emptyValue")}
													</code>
												</TableCell>
												<TableCell className="px-4 py-3">
													<div className="flex justify-end gap-1">
														<IconButton
															label={value === undefined ? t("secrets.reveal") : t("secrets.hide")}
															onClick={() => void toggleReveal(secretKey)}
															disabled={busy}
														>
															{busy ? <Spinner /> : value === undefined ? <Eye /> : <EyeOff />}
														</IconButton>
														<IconButton
															label={t("secrets.copy")}
															disabled={value === undefined}
															onClick={() => {
																void navigator.clipboard
																	.writeText(value ?? "")
																	.then(() => toast.success(t("global.copied")))
																	.catch((error) =>
																		showSecretError(toast, t("secrets.copy"), error),
																	);
															}}
														>
															<Copy />
														</IconButton>
														<DropdownMenu>
															<DropdownMenuTrigger asChild>
																<Button
																	variant="ghost"
																	size="icon"
																	aria-label={t("secrets.more", { key: secretKey })}
																	onPointerDown={(event) => {
																		actionTrigger.current = event.currentTarget;
																	}}
																	onFocus={(event) => {
																		actionTrigger.current = event.currentTarget;
																	}}
																	disabled={readOnly || busy}
																>
																	<MoreHorizontal />
																</Button>
															</DropdownMenuTrigger>
															<DropdownMenuContent align="end">
																<DropdownMenuItem onSelect={() => void editSecret(secretKey)}>
																	<Pencil />
																	{t("secrets.edit")}
																</DropdownMenuItem>
																<DropdownMenuSeparator />
																<DropdownMenuItem
																	variant="destructive"
																	onSelect={() => {
																		setDeleteConfirmation("");
																		setDeleteKey(secretKey);
																	}}
																>
																	<Trash2 />
																	{t("secrets.delete")}
																</DropdownMenuItem>
															</DropdownMenuContent>
														</DropdownMenu>
													</div>
												</TableCell>
											</TableRow>
										);
									})}
								</TableBody>
							</Table>
							{visibleKeys.length === 0 ? (
								<StatePanel icon={SearchX} title={t("secrets.noMatches")}>
									<Button variant="outline" onClick={() => setSearch("")}>
										{t("workspaces.home.clearSearch")}
									</Button>
								</StatePanel>
							) : null}
						</>
					) : null}
				</div>
				{refreshing && (
					<div
						role="status"
						className="absolute inset-0 flex items-center justify-center gap-2 bg-card/80 text-sm text-muted-foreground"
					>
						<Spinner />
						{t("secrets.loading")}
					</div>
				)}
			</div>

			<SecretEditor
				editor={editor}
				error={editorError}
				returnFocus={actionTrigger.current}
				saving={saving}
				onChange={setEditor}
				onSave={() => void saveEditor()}
				onClose={handleCloseEditor}
			/>
			<AlertDialog
				open={Boolean(deleteKey)}
				onOpenChange={(open) => {
					if (!open && !saving) {
						setDeleteKey("");
						setDeleteConfirmation("");
					}
				}}
			>
				<AlertDialogContent
					onCloseAutoFocus={(event) => {
						if (actionTrigger.current?.isConnected) {
							event.preventDefault();
							actionTrigger.current.focus();
							actionTrigger.current = null;
						}
					}}
				>
					<AlertDialogHeader>
						<AlertDialogTitle>{t("secrets.deleteTitle", { key: deleteKey })}</AlertDialogTitle>
						<AlertDialogDescription>{t("secrets.deleteDescription")}</AlertDialogDescription>
					</AlertDialogHeader>
					<form
						className="flex flex-col gap-4"
						onSubmit={(event) => {
							event.preventDefault();
							void confirmDelete();
						}}
					>
						<Field>
							<FieldLabel htmlFor="secret-delete-confirmation">
								{t("secrets.deleteConfirmation", { key: deleteKey })}
							</FieldLabel>
							<Input
								id="secret-delete-confirmation"
								value={deleteConfirmation}
								onChange={(event) => setDeleteConfirmation(event.target.value)}
								autoComplete="off"
							/>
						</Field>
						<AlertDialogFooter>
							<AlertDialogCancel disabled={saving}>{t("form.cancel")}</AlertDialogCancel>
							<Button
								type="submit"
								variant="destructive"
								disabled={saving || deleteConfirmation !== deleteKey}
							>
								{saving ? <Spinner /> : <Trash2 />}
								{t("secrets.delete")}
							</Button>
						</AlertDialogFooter>
					</form>
				</AlertDialogContent>
			</AlertDialog>
		</section>
	);
};

const SecretEditor: React.FC<{
	editor: SecretEditorState | null;
	saving: boolean;
	error: string;
	returnFocus: HTMLButtonElement | null;
	onChange(editor: SecretEditorState): void;
	onSave(): void;
	onClose(): void;
}> = ({ editor, saving, error, returnFocus, onChange, onSave, onClose }) => {
	const { t } = useTranslation();
	const [showValue, setShowValue] = useState(false);
	const [confirmClose, setConfirmClose] = useState(false);
	const isOpen = Boolean(editor);
	useEffect(() => {
		setShowValue(false);
		setConfirmClose(false);
	}, [isOpen]);
	const dirty =
		editor &&
		(editor.mode === "create"
			? Boolean(editor.key || editor.value)
			: editor.value !== editor.originalValue);
	const dirtyOwner = useId();
	const setDirty = useEnvironmentDirtyStore((state) => state.setDirty);
	const clearOwner = useEnvironmentDirtyStore((state) => state.clearOwner);
	useEffect(() => {
		setDirty(dirtyOwner, Boolean(dirty), onClose);
		return () => clearOwner(dirtyOwner);
	}, [dirty, dirtyOwner, onClose, setDirty, clearOwner]);
	function close() {
		if (saving) return;
		if (dirty) setConfirmClose(true);
		else onClose();
	}
	return (
		<Dialog
			open={isOpen}
			onOpenChange={(open) => {
				if (!open) close();
			}}
		>
			<DialogContent
				showCloseButton={!saving}
				onCloseAutoFocus={(event) => {
					if (returnFocus?.isConnected) {
						event.preventDefault();
						returnFocus.focus();
					}
				}}
			>
				<DialogHeader>
					<DialogTitle>
						{t(editor?.mode === "edit" ? "secrets.editTitle" : "secrets.createTitle")}
					</DialogTitle>
					<DialogDescription>{t("secrets.editorDescription")}</DialogDescription>
				</DialogHeader>
				<form
					className="space-y-5"
					onSubmit={(event) => {
						event.preventDefault();
						if (!saving && editor?.key.trim() && !confirmClose) onSave();
					}}
				>
					{editor ? (
						<>
							<Field>
								<FieldLabel htmlFor="secret-key">{t("secrets.key")}</FieldLabel>
								<Input
									id="secret-key"
									className="font-mono"
									value={editor.key}
									onChange={(event) =>
										onChange({ ...editor, key: event.target.value.toUpperCase() })
									}
									readOnly={editor.mode === "edit"}
									disabled={saving}
									autoComplete="off"
								/>
							</Field>
							<Field>
								<div className="flex items-center justify-between">
									<FieldLabel htmlFor="secret-value">{t("secrets.value")}</FieldLabel>
									<IconButton
										label={t(showValue ? "secrets.hide" : "secrets.reveal")}
										onClick={() => setShowValue(!showValue)}
									>
										{showValue ? <EyeOff /> : <Eye />}
									</IconButton>
								</div>
								<Input
									id="secret-value"
									type={showValue ? "text" : "password"}
									className="font-mono"
									value={editor.value}
									onChange={(event) => onChange({ ...editor, value: event.target.value })}
									disabled={saving}
									autoComplete="new-password"
								/>
							</Field>
						</>
					) : null}
					{error && <ErrorNotice>{error}</ErrorNotice>}
					{confirmClose ? (
						<>
							<p
								role="status"
								className="rounded-md border border-warning-border bg-warning-surface p-3 text-sm text-warning-foreground"
							>
								{t("form.discardDescription")}
							</p>
							<DialogFooter>
								<Button variant="outline" onClick={() => setConfirmClose(false)}>
									{t("form.continueEditing")}
								</Button>
								<Button variant="destructive" onClick={onClose}>
									{t("global.discard")}
								</Button>
							</DialogFooter>
						</>
					) : (
						<DialogFooter>
							<Button variant="outline" onClick={close} disabled={saving}>
								{t("form.cancel")}
							</Button>
							<Button type="submit" disabled={saving || !editor?.key.trim()}>
								{saving ? <Spinner /> : <ShieldCheck />}
								{t("secrets.save")}
							</Button>
						</DialogFooter>
					)}
				</form>
			</DialogContent>
		</Dialog>
	);
};

const SecretListLoading: React.FC = () => (
	<div className="space-y-1.5 p-3" role="status">
		<Skeleton className="h-8 w-full" />
		<Skeleton className="h-8 w-full opacity-70" />
		<Skeleton className="h-8 w-full opacity-40" />
	</div>
);

function showSecretError(toast: ReturnType<typeof useToast>, title: string, error: unknown) {
	const failure = error as HttpError;
	toast.error(title, { description: failure.message || String(error) });
}
