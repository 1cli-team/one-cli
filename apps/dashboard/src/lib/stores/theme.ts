import { toast } from "sonner";
import { http } from "@/lib/http";
import i18n from "@/lib/i18n";
import { createStore } from "@/lib/utils";

export type ThemeMode = "light" | "dark";
interface ThemeState {
	mode: ThemeMode;
	setMode: (mode: ThemeMode) => Promise<void>;
	toggle: () => Promise<void>;
}

let themeRequestId = 0;

export const useThemeStore = createStore<ThemeState>(
	(set, get) => ({
		mode: window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light",
		async setMode(mode) {
			const previous = get().mode;
			const seq = ++themeRequestId;
			set({ mode });
			try {
				await http.put("/preferences", { theme: mode });
			} catch {
				if (seq === themeRequestId) set({ mode: previous });
				toast.error(i18n.t("dashboard.saveFailed"));
			}
		},
		toggle() {
			return get().setMode(get().mode === "light" ? "dark" : "light");
		},
	}),
	"themeStore",
);
