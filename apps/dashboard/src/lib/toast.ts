import { toast as sonnerToast } from "sonner";

interface ToastOptions {
	description?: string;
}

const Toast = {
	success(content: string, options?: ToastOptions) {
		sonnerToast.success(content, { duration: 3000, description: options?.description });
	},

	warning(content: string, options?: ToastOptions) {
		sonnerToast.warning(content, { duration: 4000, description: options?.description });
	},

	error(content: string, options?: ToastOptions) {
		sonnerToast.error(content, { duration: 5000, description: options?.description });
	},
};

export default Toast;
