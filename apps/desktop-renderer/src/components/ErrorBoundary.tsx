import { AlertTriangle, Home, RotateCcw } from "lucide-react";
import React from "react";
import { useTranslation } from "react-i18next";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { Button } from "@/components/ui/button";
import { PageHeader } from "@/components/ui/page-layout";
import { ScrollArea } from "@/components/ui/scroll-area";

interface ErrorBoundaryState {
	hasError: boolean;
	error?: Error;
	errorId?: string;
}

interface ErrorBoundaryProps {
	children: React.ReactNode;
	fallback?: React.ComponentType<{ error?: Error; resetError: () => void }>;
	onError?: (error: Error, errorInfo: React.ErrorInfo) => void;
}

class ErrorBoundaryClass extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
	constructor(props: ErrorBoundaryProps) {
		super(props);
		this.state = { hasError: false };
	}

	static getDerivedStateFromError(error: Error): ErrorBoundaryState {
		// 生成错误 ID
		const errorId = Math.random().toString(36).substring(2, 15);
		return {
			hasError: true,
			error,
			errorId,
		};
	}

	componentDidCatch(error: Error, errorInfo: React.ErrorInfo) {
		// 调用自定义错误处理
		this.props.onError?.(error, errorInfo);

		// 开发环境下打印详细错误信息
		console.group("🚨 ErrorBoundary caught an error");
		console.error("Error:", error);
		console.error("Component Stack:", errorInfo.componentStack);
		console.groupEnd();
	}

	handleReset = () => {
		this.setState({ hasError: false, error: undefined, errorId: undefined });
	};

	render() {
		if (this.state.hasError) {
			// 如果提供了自定义 fallback 组件
			if (this.props.fallback) {
				const FallbackComponent = this.props.fallback;
				return <FallbackComponent error={this.state.error} resetError={this.handleReset} />;
			}

			// 默认错误 UI
			return (
				<DefaultErrorFallback
					error={this.state.error}
					resetError={this.handleReset}
					errorId={this.state.errorId}
				/>
			);
		}

		return this.props.children;
	}
}

// 默认错误回退组件
const DefaultErrorFallback: React.FC<{
	error?: Error;
	resetError: () => void;
	errorId?: string;
}> = ({ error, resetError, errorId }) => {
	const isDev = !import.meta.env.PROD;
	const { t } = useTranslation();

	return (
		<ScrollArea className="window-fallback h-dvh bg-background text-foreground">
			<div className="flex min-h-dvh items-center justify-center px-6 py-10">
				<section className="flex w-full max-w-2xl flex-col gap-4 rounded-lg border border-border bg-card p-6">
					<PageHeader
						title={t("errorBoundary.title")}
						description={t("errorBoundary.body")}
						status={<AlertTriangle aria-hidden="true" className="size-5 text-error-foreground" />}
						actions={<LanguageSwitcher />}
					/>
					<div className="flex flex-col gap-6">
						{errorId ? (
							<div className="text-sm">
								<span className="text-muted-foreground">{t("errorBoundary.errorId")} </span>
								<code className="font-mono text-foreground">{errorId}</code>
							</div>
						) : null}

						{isDev && error ? (
							<div className="flex flex-col gap-3">
								<p className="text-sm font-medium text-destructive">
									{t("errorBoundary.devDetails")}
								</p>
								<ScrollArea
									orientation="both"
									className="max-h-80 rounded-lg border border-border bg-card"
								>
									<pre className="p-4 font-mono text-xs leading-6 text-muted-foreground">
										{error.message}
										{error.stack ? `\n\nStack trace:\n${error.stack}` : ""}
									</pre>
								</ScrollArea>
							</div>
						) : null}

						<div className="flex flex-wrap gap-3">
							<Button onClick={resetError}>
								<RotateCcw />
								{t("errorBoundary.reload")}
							</Button>
							<Button
								variant="outline"
								onClick={() => {
									window.location.hash = "#/";
									window.location.reload();
								}}
							>
								<Home />
								{t("errorBoundary.home")}
							</Button>
						</div>
					</div>
				</section>
			</div>
		</ScrollArea>
	);
};

export const ErrorBoundary: React.FC<ErrorBoundaryProps> = ({ children, ...props }) => {
	return <ErrorBoundaryClass {...props}>{children}</ErrorBoundaryClass>;
};
