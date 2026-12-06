import { Layers3 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router-dom";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "@/components/ui/select";
import {
	DASHBOARD_ENVIRONMENTS,
	environmentFromSearch,
	type DashboardEnvironment,
} from "@/features/environment-context/environment";

/**
 * EnvironmentSelector is a tab-local Dashboard view context. It only updates
 * the URL and deliberately does not call a write API or change the Workspace
 * fixed CLI default environment.
 */
export function EnvironmentSelector({
	variant = "default",
	environments = DASHBOARD_ENVIRONMENTS,
}: {
	variant?: "default" | "icon";
	environments?: readonly string[];
}) {
	const { t } = useTranslation();
	const [searchParams, setSearchParams] = useSearchParams();
	const selected = environmentFromSearch(searchParams.toString());
	const baseEnvironments = environments.length > 0 ? environments : DASHBOARD_ENVIRONMENTS;
	const visibleEnvironments = baseEnvironments.includes(selected)
		? baseEnvironments
		: [selected, ...baseEnvironments];
	const label = t("environmentSwitcher.label", { defaultValue: "Environment" });
	const selectedLabel = t(`environmentSwitcher.${selected}`, { defaultValue: selected });

	function selectEnvironment(environment: DashboardEnvironment) {
		const next = new URLSearchParams(searchParams);
		next.set("env", environment);
		setSearchParams(next, { replace: true });
	}

	return (
		<>
			<Select
				value={selected}
				onValueChange={(value) => selectEnvironment(value as DashboardEnvironment)}
			>
				<SelectTrigger
					size="sm"
					showChevron={variant !== "icon"}
					className={
						variant === "icon"
							? "h-9 w-9 shrink-0 justify-center border-0 bg-transparent p-0 shadow-none hover:bg-accent"
							: "w-20 shrink-0 px-2 text-xs font-medium ud-sm:w-28 [&>span:first-child]:truncate"
					}
					title={variant === "icon" ? `${label}: ${selectedLabel}` : undefined}
					aria-label={`${label}: ${selectedLabel}`}
				>
					{variant === "icon" ? <Layers3 className="size-4" /> : <SelectValue />}
				</SelectTrigger>
				<SelectContent>
					{visibleEnvironments.map((environment) => (
						<SelectItem key={environment} value={environment} className="font-mono text-xs">
							{t(`environmentSwitcher.${environment}`, {
								defaultValue: environment,
							})}
						</SelectItem>
					))}
				</SelectContent>
			</Select>
		</>
	);
}
