type BrandMarkProps = {
	className?: string;
};

export function BrandMark({ className = "" }: BrandMarkProps) {
	const rootClass = ["inline-flex items-center", className].filter(Boolean).join(" ");

	return (
		<span className={rootClass}>
			<img src="/brand/logo-inverted.svg" alt="" className="h-8 w-auto" />
		</span>
	);
}
