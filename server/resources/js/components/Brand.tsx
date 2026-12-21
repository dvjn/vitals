/** The app's mark and name. */
export function Brand({ name = 'Vitals', className = '' }: { name?: string; className?: string }) {
    return (
        <span className={`inline-flex items-center gap-2 type-display text-2xl ${className}`}>
            <svg viewBox="0 0 16 16" width="20" height="20" aria-hidden="true" className="text-fg dark:text-accent">
                <path
                    d="M8 2 14.5 14h-13Z"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.75"
                    strokeLinejoin="round"
                />
            </svg>
            {name}
        </span>
    );
}
