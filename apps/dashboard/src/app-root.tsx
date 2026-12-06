import React from "react";
import ReactDOM from "react-dom/client";
import { createBrowserRouter, RouterProvider } from "react-router-dom";
import { ErrorBoundary } from "./components/ErrorBoundary";
import { SWRProvider } from "./providers/SWRProvider";
import { routes } from "./router/routes";
import { I18nProvider } from "./providers/I18nProvider";
import { ThemeProvider } from "./providers/ThemeProvider";
import "@/lib/i18n";
import "@/styles/index.css";

const router = createBrowserRouter(routes);

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
	<React.StrictMode>
		<ThemeProvider>
			<I18nProvider>
				<SWRProvider>
					<ErrorBoundary>
						<RouterProvider router={router} />
					</ErrorBoundary>
				</SWRProvider>
			</I18nProvider>
		</ThemeProvider>
	</React.StrictMode>,
);
