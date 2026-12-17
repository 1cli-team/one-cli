import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router-dom";
import {
	Select,
	SelectContent,
	SelectGroup,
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
	environments = DASHBOARD_ENVIRONMENTS,
}: {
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
	const items = Object.fromEntries(
		visibleEnvironments.map((environment) => [
			environment,
			t(`environmentSwitcher.${environment}`, { defaultValue: environment }),
		]),
	);

	function selectEnvironment(environment: DashboardEnvironment) {
		const next = new URLSearchParams(searchParams);
		next.set("env", environment);
		setSearchParams(next, { replace: true });
	}

	return (
		<Select
			items={items}
			value={selected}
			onValueChange={(value) => {
				if (value) selectEnvironment(value as DashboardEnvironment);
			}}
		>
			<SelectTrigger
				size="sm"
				className="w-20 shrink-0 px-2 text-xs font-medium ud-sm:w-28 [&>span:first-child]:truncate"
				aria-label={`${label}: ${selectedLabel}`}
			>
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				<SelectGroup>
					{visibleEnvironments.map((environment) => (
						<SelectItem key={environment} value={environment} className="font-mono text-xs">
							{items[environment]}
						</SelectItem>
					))}
				</SelectGroup>
			</SelectContent>
		</Select>
	);
}
