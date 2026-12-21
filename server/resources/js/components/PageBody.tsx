import type { ReactNode } from 'react';
import { card } from '@/components/ui/styles';

/** The body of a settings page: its sections as cards in one column. */
export function PageBody({ children }: { children?: ReactNode }) {
    return <div className="flex max-w-3xl min-w-0 flex-col gap-2 py-4">{children}</div>;
}

export function PageSection({ title, lead, children }: { title?: string; lead?: ReactNode; children: ReactNode }) {
    return (
        <section className={`flex min-w-0 flex-col gap-4 ${card}`}>
            {(title || lead) && (
                <div className="flex flex-col gap-1">
                    {title && <h2 className="type-display text-2xl">{title}</h2>}
                    {lead && <p className="text-mute">{lead}</p>}
                </div>
            )}
            {children}
        </section>
    );
}
