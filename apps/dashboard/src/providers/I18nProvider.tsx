import { useEffect, type ReactNode } from "react";
import i18n from "@/lib/i18n";
import { useLocaleStore } from "@/lib/stores/locale";

export function I18nProvider({ children }: { children: ReactNode }) {
	const resolved = useLocaleStore((s) => s.resolved);
	useEffect(() => {
		void i18n.changeLanguage(resolved);
		document.documentElement.lang = resolved;
	}, [resolved]);
	return <>{children}</>;
}
