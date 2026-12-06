import { getPreferences } from "@/api/preferences";
import { setBrowserSession } from "@/lib/http";
import i18n, { detectBrowserLocale } from "@/lib/i18n";
import { resolveLocale, useLocaleStore } from "@/lib/stores/locale";
import { useThemeStore } from "@/lib/stores/theme";
import "@/styles/index.css";

async function mount() {
	await i18n.changeLanguage(detectBrowserLocale());
	const ticket = new URLSearchParams(location.hash.slice(1)).get("launch");
	if (ticket) {
		history.replaceState(null, "", location.pathname + location.search);
		const response = await fetch("/api/browser-session", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ ticket }),
		});
		if (!response.ok) throw { status: response.status };
		const { proof } = await response.json();
		setBrowserSession(proof);
	}

	const preferences = await getPreferences();
	const resolved = resolveLocale(preferences.stored_locale);
	useLocaleStore.setState({ mode: preferences.stored_locale, resolved });
	await i18n.changeLanguage(resolved);
	if (preferences.theme) useThemeStore.setState({ mode: preferences.theme });
	await import("./app-root");
}

void mount().catch((error) => {
	const root = document.getElementById("root");
	if (!root) return;
	root.className = "grid min-h-screen place-items-center bg-background p-6 text-foreground";
	root.setAttribute("role", "alert");
	root.textContent =
		error?.status === 401 || error?.status === 403
			? i18n.t("dashboard.launchRequired")
			: error?.message || i18n.t("dashboard.unavailable");
});
