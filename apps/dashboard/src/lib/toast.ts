import { toast as sonnerToast } from "sonner";

export interface ToastOptions {
	duration?: number;
	key?: string;
	className?: string;
	description?: string;
}

const DEFAULT_DURATION = 3;
const generateToastId = () => Math.random().toString(36).substring(2, 15);

const toDuration = (duration?: number) => {
	if (duration === 0) return Number.POSITIVE_INFINITY;
	return (duration ?? DEFAULT_DURATION) * 1000;
};

const resolveToastId = (options?: ToastOptions) => options?.key ?? generateToastId();

const toToastOptions = (options?: ToastOptions, key?: string) => ({
	id: key ?? options?.key,
	duration: toDuration(options?.duration),
	className: options?.className,
	description: options?.description,
});

const Toast = {
	success(content: string, options?: ToastOptions) {
		const key = resolveToastId(options);
		sonnerToast.success(content, toToastOptions(options, key));
		return key;
	},

	warning(content: string, options?: ToastOptions) {
		const key = resolveToastId(options);
		sonnerToast.warning(
			content,
			toToastOptions({ ...options, duration: options?.duration ?? 4 }, key),
		);
		return key;
	},

	error(content: string, options?: ToastOptions) {
		const key = resolveToastId(options);
		sonnerToast.error(
			content,
			toToastOptions({ ...options, duration: options?.duration ?? 5 }, key),
		);
		return key;
	},
};

export default Toast;
