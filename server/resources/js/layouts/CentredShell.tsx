import { Brand } from '@/components/Brand';
import type { ReactNode } from 'react';

/** The frame of the pages outside the app, such as signing in. */
export function CentredShell({ title, lead, children }: { title: string; lead?: ReactNode; children?: ReactNode }) {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center p-4">
            <div className="flex w-full max-w-sm flex-col gap-6">
                <Brand className="border-b-2 border-fg pb-3" />
                <div className="flex flex-col gap-2">
                    <h1 className="type-display text-4xl">{title}</h1>
                    {lead && <p className="text-mute">{lead}</p>}
                </div>
                {children}
            </div>
        </main>
    );
}
