import { Link, router, usePage } from '@inertiajs/react';
import { ChevronDown, Database, LogOut, Server, Upload, User, type LucideIcon } from 'lucide-react';
import { Brand } from '@/components/Brand';
import { buttonClass } from '@/components/ui/button';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { buttonRing } from '@/components/ui/styles';
import type { SharedProps } from '@/types';

/**
 * The top of every signed-in page: the app's mark, which is the way Home;
 * Records as a plain link; Import, the one filled button; and the person's
 * menu, which holds the settings levels and Sign Out. Below `sm` Records is
 * only in the menu.
 */
export function TopBar() {
    const page = usePage<SharedProps>();
    const path = page.url.split('?')[0];
    const records = path.startsWith('/records') || path.startsWith('/days');
    return (
        <header className="flex h-bar items-center gap-2 border-b-2 border-fg sm:gap-3">
            <Link href="/" aria-label={`${page.props.name}, home`} className={`mr-auto rounded-control ${buttonRing}`}>
                <Brand name={page.props.name} />
            </Link>
            <nav aria-label="App" className="flex items-center gap-2 sm:gap-3">
                <Link
                    href="/records"
                    aria-current={records ? 'page' : undefined}
                    className={`flex h-control items-center gap-1.5 rounded-control px-3 type-display text-lg hover:bg-soft hover:text-fg max-sm:hidden ${buttonRing} ${records ? 'text-fg' : 'text-mute'}`}
                >
                    <Database size={16} aria-hidden="true" />
                    Records
                </Link>
                <Link
                    href="/imports"
                    aria-current={path.startsWith('/imports') ? 'page' : undefined}
                    className={`${buttonClass('primary')} px-4 sm:px-5`}
                >
                    <span className="unslant inline-flex items-center gap-1.5">
                        <Upload size={16} aria-hidden="true" />
                        Import
                    </span>
                </Link>
            </nav>
            <UserMenu path={path} />
        </header>
    );
}

function UserMenu({ path }: { path: string }) {
    const { user } = usePage<SharedProps>().props;
    if (!user) return null;
    const place = (label: string, href: string, icon: LucideIcon, at = href): MenuAction => ({
        label,
        icon,
        current: path.startsWith(at),
        onSelect: () => router.visit(href),
    });
    const initials = user.name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((w) => w[0])
        .join('');
    return (
        <div>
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
                        <span className="max-w-40 truncate font-semibold max-md:hidden">{user.name}</span>
                        <ChevronDown size={16} aria-hidden="true" className="text-mute" />
                    </button>
                }
                actions={[
                    place('Records', '/records', Database),
                    place('Account', '/account', User),
                    ...(user.admin ? [place('Admin', '/admin', Server)] : []),
                    { label: 'Sign Out', icon: LogOut, separated: true, onSelect: () => router.post('/logout') },
                ]}
            />
        </div>
    );
}
