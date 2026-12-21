import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import type { Section } from '@/components/shell/sections';
import { TopBar } from '@/components/shell/TopBar';
import { Kbd } from '@/components/ui/button';
import { focusRing } from '@/components/ui/styles';
import { Toaster } from '@/components/ui/toast';
import type { SharedProps } from '@/types';

/**
 * The frame of every signed-in page: the top bar, the page's title and
 * actions, and the footer's keys. A page of a `section`, one level of
 * settings, takes the level as its title, and gets the level's pages as tabs
 * under it.
 */
export function AppShell({
    section,
    title: pageTitle,
    actions,
    keys = [],
    children,
}: {
    section?: Section;
    title?: string;
    actions?: ReactNode;
    keys?: [string, string][];
    children: ReactNode;
}) {
    const page = usePage<SharedProps>();
    const path = page.url.split('?')[0];
    const title = section?.label ?? pageTitle;

    return (
        <div className="flex min-h-dvh flex-col">
            <div className="mx-auto flex w-full max-w-6xl flex-1 flex-col px-4">
                <TopBar />
                <main className="flex min-w-0 flex-1 flex-col">
                    {(title || actions) && (
                        <div className="flex flex-wrap items-end gap-x-4 gap-y-3 pt-6 pb-2">
                            {title && <h1 className="min-w-0 flex-1 truncate type-display text-5xl">{title}</h1>}
                            {actions && (
                                <div className="ml-auto flex flex-wrap items-center justify-end gap-3">{actions}</div>
                            )}
                        </div>
                    )}
                    {section && (
                        <nav
                            aria-label={section.label}
                            className="flex flex-none gap-5 overflow-x-auto border-b border-line [scrollbar-width:none]"
                        >
                            {section.links
                                .filter((l) => !l.password || page.props.passwords)
                                .map((l) => (
                                    <Link
                                        key={l.href}
                                        href={l.href}
                                        aria-current={path === l.href ? 'page' : undefined}
                                        className={`-mb-px flex h-row flex-none items-center border-b-3 font-display text-base font-bold tracking-wider whitespace-nowrap uppercase ${focusRing} ${path === l.href ? 'border-fg text-fg dark:border-accent' : 'border-transparent text-mute hover:text-fg'}`}
                                    >
                                        {l.label}
                                    </Link>
                                ))}
                        </nav>
                    )}
                    <div className="min-w-0 flex-1">{children}</div>
                </main>
                {keys.length > 0 && (
                    <footer className="flex h-row flex-none items-center gap-4 border-t border-line text-meta text-mute max-md:hidden">
                        {keys.map(([k, label]) => (
                            <span key={k} className="flex items-center gap-1.5">
                                <Kbd>{k}</Kbd>
                                {label}
                            </span>
                        ))}
                    </footer>
                )}
            </div>
            <Toaster />
        </div>
    );
}
