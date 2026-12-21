import { Link, router, usePage } from '@inertiajs/react';
import { Activity, Import, LogOut, Server, User, type LucideIcon } from 'lucide-react';
import { Brand } from '@/components/Brand';
import { Menu } from '@/components/ui/menu';
import { buttonRing } from '@/components/ui/styles';
import type { SharedProps } from '@/types';

interface Tab {
    href: string;
    label: string;
    icon: LucideIcon;
    current: boolean;
}

/**
 * The top of every signed-in page: the app's mark, its places as slanted tabs
 * (Home, Imports, Account, and Admin for instance admins), and the person's menu.
 * Below `md` the tabs take a row of their own under the mark, sharing it
 * equally; below `sm` they drop their icons.
 */
export function TopBar() {
    const page = usePage<SharedProps>();
    const { name, user } = page.props;
    const path = page.url.split('?')[0];
    const tabs: Tab[] = [
        { href: '/', label: 'Home', icon: Activity, current: path === '/' },
        { href: '/imports', label: 'Imports', icon: Import, current: path.startsWith('/imports') },
        { href: '/account', label: 'Account', icon: User, current: path.startsWith('/account') },
        ...(user?.admin ? [{ href: '/admin', label: 'Admin', icon: Server, current: path.startsWith('/admin') }] : []),
    ];
    return (
        <header className="flex min-h-bar flex-wrap items-center gap-x-6 border-b-2 border-fg">
            <Link href="/" className={`rounded-control ${buttonRing}`}>
                <Brand name={name} />
            </Link>
            <nav
                aria-label="App"
                className="order-3 flex w-full gap-1 px-1 pt-1 pb-3 md:order-none md:-mx-2 md:w-auto md:px-2 md:py-1"
            >
                {tabs.map((t) => (
                    <Link
                        key={t.href}
                        href={t.href}
                        aria-current={t.current ? 'page' : undefined}
                        className={`slant flex h-control min-w-0 flex-1 items-center justify-center rounded-sm px-2 type-display text-base sm:flex-none sm:px-4 sm:text-lg ${buttonRing} ${t.current ? 'bg-accent text-on-accent' : 'text-mute hover:bg-soft hover:text-fg'}`}
                    >
                        <span className="unslant inline-flex items-center gap-1.5">
                            <t.icon size={16} aria-hidden="true" className="max-sm:hidden" />
                            {t.label}
                        </span>
                    </Link>
                ))}
            </nav>
            <UserMenu />
        </header>
    );
}

function UserMenu() {
    const { user } = usePage<SharedProps>().props;
    if (!user) return null;
    const initials = user.name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((w) => w[0])
        .join('');
    return (
        <div className="ml-auto">
            <Menu
                trigger={
                    <button
                        type="button"
                        aria-label={`${user.name}, account menu`}
                        className={`flex h-control cursor-pointer items-center gap-2 rounded-control pr-2 pl-1 hover:bg-soft data-open:bg-soft ${buttonRing}`}
                    >
                        <span className="grid size-8 place-items-center rounded-control bg-soft type-display text-base">
                            {initials || '?'}
                        </span>
                        <span className="max-w-40 truncate font-semibold max-sm:hidden">{user.name}</span>
                    </button>
                }
                actions={[{ label: 'Sign Out', icon: LogOut, onSelect: () => router.post('/logout') }]}
            />
        </div>
    );
}
