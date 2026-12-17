import { toast } from "sonner";
import i18n, { detectBrowserLocale, type SupportedLocale } from "@/lib/i18n";
import { putLocale, type StoredLocale } from "@/api/preferences";
import { createStore } from "@/lib/utils";
export type LocaleMode = StoredLocale;
export function resolveLocale(mode: LocaleMode, serverResolved?: SupportedLocale): SupportedLocale {
	if (mode !== "auto") return mode;
	return serverResolved ?? detectBrowserLocale();
}
let localeRequestId = 0;

export const useLocaleStore = createStore<{
	mode: LocaleMode;
	resolved: SupportedLocale;
	setMode: (mode: LocaleMode) => Promise<void>;
}>(
	(set) => ({
		mode: "auto",
		resolved: detectBrowserLocale(),
		async setMode(mode) {
			const seq = ++localeRequestId;
			try {
				const p = await putLocale(mode);
				if (seq === localeRequestId) {
					set({ mode: p.stored_locale, resolved: resolveLocale(p.stored_locale, p.resolved) });
				}
			} catch {
				toast.error(i18n.t("dashboard.saveFailed"));
			}
		},
	}),
	"localeStore",
);
