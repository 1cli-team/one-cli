import { getPreferences } from "@/api/preferences";
import { setBrowserSession } from "@/lib/http";
import i18n, { detectBrowserLocale } from "@/lib/i18n";
import { resolveLocale, useLocaleStore } from "@/lib/stores/locale";
import { useThemeStore } from "@/lib/stores/theme";
import "@/styles/index.css";

async function mount() {
	await i18n.changeLanguage(detectBrowserLocale());
	const initialTheme = useThemeStore.getState().mode;
	document.documentElement.setAttribute("data-theme", initialTheme);
	document.documentElement.classList.toggle("dark", initialTheme === "dark");
	document.documentElement.classList.toggle("light", initialTheme === "light");
	document.documentElement.style.colorScheme = initialTheme;

	const ticket = new URLSearchParams(location.hash.slice(1)).get("launch");
	if (ticket) {
		const response = await fetch("/api/browser-session", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ ticket }),
		});
		if (!response.ok) throw { status: response.status };
		const { proof } = await response.json();
		setBrowserSession(proof);
		history.replaceState(null, "", location.pathname + location.search);
	}

	const preferences = await getPreferences();
	const resolved = resolveLocale(preferences.stored_locale, preferences.resolved);
	useLocaleStore.setState({ mode: preferences.stored_locale, resolved });
	await i18n.changeLanguage(resolved);
	if (preferences.theme) {
		useThemeStore.setState({ mode: preferences.theme });
		document.documentElement.setAttribute("data-theme", preferences.theme);
		document.documentElement.classList.toggle("dark", preferences.theme === "dark");
		document.documentElement.classList.toggle("light", preferences.theme === "light");
		document.documentElement.style.colorScheme = preferences.theme;
	}
	await import("./app-root");
}

void mount().catch((error) => {
	const root = document.getElementById("root");
	if (!root) return;
	root.className = "grid min-h-screen place-items-center bg-background p-6 text-foreground";
	root.setAttribute("role", "alert");
	const status =
		typeof error === "object" && error ? (error as { status?: number }).status : undefined;
	const code = typeof error === "object" && error ? (error as { code?: string }).code : undefined;
	const msg =
		typeof error === "object" && error ? (error as { message?: string }).message : undefined;
	root.textContent =
		status === 401 || status === 403
			? i18n.t("dashboard.launchRequired")
			: status === 0 || code === "NETWORK_ERROR" || error instanceof TypeError
				? i18n.t("dashboard.unavailable")
				: msg || i18n.t("dashboard.unavailable");
});
