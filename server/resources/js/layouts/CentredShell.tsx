import type { ReactNode } from 'react';

/** The frame of the pages outside the app, such as signing in. */
export function CentredShell({ title, lead, children }: { title: string; lead?: ReactNode; children?: ReactNode }) {
    return (
        <main className="flex min-h-screen flex-col items-center justify-center p-4">
            <div className="flex w-full max-w-80 flex-col gap-4">
                <span className="font-bold">Vitals</span>
                <div className="flex flex-col gap-1">
                    <h1 className="text-lg font-semibold">{title}</h1>
                    {lead && <p className="text-mute">{lead}</p>}
                </div>
                {children}
            </div>
        </main>
    );
}
