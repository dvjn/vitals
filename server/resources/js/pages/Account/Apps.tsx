import { router } from '@inertiajs/react';
import { Ellipsis, Trash } from 'lucide-react';
import { Fragment, useState } from 'react';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Menu } from '@/components/ui/menu';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';

interface App {
    id: number;
    name: string;
    target: string;
    scopes: string[];
    approved_at: string;
    last_used_at: string | null;
}

interface Scope {
    name: string;
    label: string;
}

const head = ['App', { label: 'Access', className: 'max-md:hidden' }, 'Last used', ''];
const short: Record<string, string> = { 'health:read': 'Read', 'health:write': 'Add records' };
const date = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });

export default function Apps({ apps, scopes }: { apps: App[]; scopes: Scope[] }) {
    const [open, setOpen] = useState<number | null>(null);
    const access = (a: App) => a.scopes.map((s) => short[s] ?? scopes.find((x) => x.name === s)?.label ?? s).join(', ');
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <PageSection lead="Apps you allowed to read or add to your records. Revoking signs an app out; connecting it again asks again.">
                    <Table head={head} empty={apps.length ? undefined : 'No connected apps.'}>
                        {apps.map((a) => (
                            <Fragment key={a.id}>
                                <tr className={row}>
                                    <td className="py-2 pr-4">
                                        <div className="font-semibold">{a.name}</div>
                                        <div className="text-meta text-mute">
                                            <span className="break-all">{a.target}</span> ·{' '}
                                            <span className="whitespace-nowrap">
                                                allowed {date.format(new Date(a.approved_at))}
                                            </span>
                                        </div>
                                        <div className="text-meta text-mute md:hidden">{access(a)}</div>
                                    </td>
                                    <td className="pr-4 whitespace-nowrap text-mute max-md:hidden">{access(a)}</td>
                                    <td className="pr-4 whitespace-nowrap text-mute">
                                        {a.last_used_at ? date.format(new Date(a.last_used_at)) : 'Never'}
                                    </td>
                                    <td className="w-px text-right">
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${a.name}`}>
                                                    <Ellipsis size={16} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={[
                                                {
                                                    label: 'Revoke',
                                                    icon: Trash,
                                                    danger: true,
                                                    onSelect: () => setOpen(a.id),
                                                },
                                            ]}
                                        />
                                    </td>
                                </tr>
                                {open === a.id && (
                                    <tr>
                                        <td colSpan={head.length} className="py-2">
                                            <Revoke app={a} onDone={() => setOpen(null)} />
                                        </td>
                                    </tr>
                                )}
                            </Fragment>
                        ))}
                    </Table>
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

function Revoke({ app, onDone }: { app: App; onDone: () => void }) {
    const [processing, setProcessing] = useState(false);
    return (
        <div className="flex flex-wrap items-center gap-3">
            <span>
                Revoke <span className="font-semibold">{app.name}</span>'s access?
            </span>
            <div className="flex gap-2">
                <Button
                    variant="danger"
                    disabled={processing}
                    onClick={() =>
                        router.delete(`/account/apps/${app.id}`, {
                            preserveScroll: true,
                            onStart: () => setProcessing(true),
                            onSuccess: onDone,
                            onFinish: () => setProcessing(false),
                        })
                    }
                >
                    <Trash size={16} aria-hidden="true" />
                    Revoke
                </Button>
                <Button variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </div>
    );
}
