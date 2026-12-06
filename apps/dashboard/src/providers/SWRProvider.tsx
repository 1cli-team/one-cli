import type React from "react";
import { SWRConfig } from "swr";

export const SWRProvider: React.FC<React.PropsWithChildren> = ({ children }) => {
	return (
		<SWRConfig
			value={{
				refreshInterval: 0,
				revalidateOnReconnect: true,
				shouldRetryOnError: (error) => {
					const status = (error as { status?: number } | undefined)?.status;
					return status === undefined || status === 0 || status >= 500;
				},
				errorRetryCount: 3,
				errorRetryInterval: 5000,
				dedupingInterval: 2000,
			}}
		>
			{children}
		</SWRConfig>
	);
};
