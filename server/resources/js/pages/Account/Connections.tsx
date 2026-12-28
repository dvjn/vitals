import { router, usePoll } from '@inertiajs/react';
import { Ellipsis, Link2, RefreshCw, Unlink } from 'lucide-react';
import { Fragment, useEffect, useState } from 'react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button, buttonClass, IconButton } from '@/components/ui/button';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { row, Table } from '@/components/ui/table';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';

type Status = 'connected' | 'not_linked' | 'relink';

interface Connection {
    provider: string;
    name: string;
    connected: boolean;
    status: Status | null;
    syncing: boolean;
    last_sync_at: string | null;
    last_error: string | null;
    link_url: string;
}

interface Setup {
    name: string;
    redirect_uri: string;
    variables: string[];
}

interface Result {
    provider: string;
    result: 'connected' | 'not_linked' | 'not_enabled' | 'denied' | 'failed';
}

const head = ['Service', { label: 'Status', className: 'max-sm:hidden' }, 'Last sync', ''];
const only = ['connections'];
const badge = 'inline-flex h-5 items-center px-1.5 font-display text-xs font-bold tracking-wider uppercase';
const synced = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

function status(c: Connection): { label: string; look: string } {
    if (c.syncing) return { label: 'Syncing', look: 'bg-accent-soft text-accent-text' };
    switch (c.status) {
        case 'connected':
            return { label: 'Connected', look: 'bg-accent text-on-accent' };
        case 'not_linked':
            return { label: 'Not linked', look: 'bg-soft text-danger' };
        case 'relink':
            return { label: 'Connect again', look: 'bg-soft text-danger' };
        default:
            return { label: 'Not connected', look: 'bg-soft text-mute' };
    }
}

function announce({ provider, result }: Result) {
    switch (result) {
        case 'connected':
            toast.success(`${provider} connected`, { description: 'Its history is syncing now.' });
            break;
        case 'not_linked':
            toast.error(`${provider} isn't set up for this account`, {
                description: `Sign in to the ${provider} app with it, then Sync Now.`,
            });
            break;
        case 'not_enabled':
            toast.error(`${provider} isn't ready on this server`, {
                description: `The ${provider} API isn't enabled in the server's Google Cloud project.`,
            });
            break;
        case 'denied':
            toast(`${provider} not connected`, { description: 'Access was declined.' });
            break;
        default:
            toast.error(`${provider} not connected`, { description: 'Linking failed. Try again.' });
    }
}

export default function Connections({
    connections,
    setup,
    result,
}: {
    connections: Connection[];
    setup?: Setup[];
    result: Result | null;
}) {
    const [open, setOpen] = useState<string | null>(null);
    // A connection that hasn't synced yet is waiting for its first sync.
    const busy = connections.some((c) => c.syncing || (c.status === 'connected' && !c.last_sync_at && !c.last_error));
    const { start, stop } = usePoll(3000, { only }, { autoStart: false });
    useEffect(() => {
        if (busy) start();
        else stop();
        return stop;
    }, [busy, start, stop]);
    useEffect(() => {
        if (!result) return;
        announce(result);
        router.replace({
            url: window.location.pathname,
            props: (props) => ({ ...props, result: null }),
            preserveScroll: true,
            preserveState: true,
        });
    }, [result]);

    return (
        <AppShell section={accountSection}>
            <PageBody>
                <PageSection lead="Services the server syncs your records from, every few hours. Records already synced stay when you disconnect.">
                    <Table head={head} empty={connections.length ? undefined : 'No services to connect.'}>
                        {connections.map((c) => (
                            <Fragment key={c.provider}>
                                <tr className={row}>
                                    <td className="py-2 pr-4">
                                        <div className="font-semibold">{c.name}</div>
                                        <div className="mt-0.5 sm:hidden">
                                            <Badge connection={c} />
                                        </div>
                                    </td>
                                    <td className="pr-4 max-sm:hidden">
                                        <Badge connection={c} />
                                    </td>
                                    <td className="pr-4 whitespace-nowrap text-mute">
                                        {c.last_sync_at ? synced.format(new Date(c.last_sync_at)) : 'Never'}
                                    </td>
                                    <td className="w-px py-2 text-right">
                                        {c.connected ? (
                                            <Actions connection={c} onDisconnect={() => setOpen(c.provider)} />
                                        ) : (
                                            <a href={c.link_url} className={buttonClass('secondary')}>
                                                <Link2 size={16} aria-hidden="true" />
                                                Connect
                                            </a>
                                        )}
                                    </td>
                                </tr>
                                {c.last_error && (
                                    <tr className="border-b border-line">
                                        <td
                                            colSpan={head.length}
                                            className={`pb-2 ${c.status === 'connected' ? 'text-mute' : 'text-danger'}`}
                                        >
                                            {c.last_error}
                                        </td>
                                    </tr>
                                )}
                                {open === c.provider && (
                                    <tr>
                                        <td colSpan={head.length} className="py-2">
                                            <Disconnect connection={c} onDone={() => setOpen(null)} />
                                        </td>
                                    </tr>
                                )}
                            </Fragment>
                        ))}
                    </Table>
                </PageSection>
                {setup && <SetupHint setup={setup} />}
            </PageBody>
        </AppShell>
    );
}

function Badge({ connection }: { connection: Connection }) {
    const s = status(connection);
    return <span className={`${badge} ${s.look}`}>{s.label}</span>;
}

function Actions({ connection: c, onDisconnect }: { connection: Connection; onDisconnect: () => void }) {
    const actions: MenuAction[] = [];
    if (c.status !== 'relink') {
        actions.push({
            label: 'Sync Now',
            icon: RefreshCw,
            disabled: c.syncing,
            onSelect: () =>
                router.post(`/account/connections/${c.provider}/sync`, undefined, {
                    preserveScroll: true,
                    onSuccess: () => toast.success(`${c.name} sync queued`),
                }),
        });
    }
    if (c.status !== 'connected') {
        actions.push({ label: 'Connect Again', icon: Link2, onSelect: () => window.location.assign(c.link_url) });
    }
    actions.push({ label: 'Disconnect', icon: Unlink, danger: true, separated: true, onSelect: onDisconnect });
    return (
        <Menu
            trigger={
                <IconButton label={`Actions for ${c.name}`}>
                    <Ellipsis size={16} aria-hidden="true" />
                </IconButton>
            }
            actions={actions}
        />
    );
}

function Disconnect({ connection, onDone }: { connection: Connection; onDone: () => void }) {
    const [processing, setProcessing] = useState(false);
    return (
        <div className="flex flex-wrap items-center gap-3">
            <span>
                Disconnect <span className="font-semibold">{connection.name}</span>? Its records stay.
            </span>
            <div className="flex gap-2">
                <Button
                    variant="danger"
                    disabled={processing}
                    onClick={() =>
                        router.delete(`/account/connections/${connection.provider}`, {
                            preserveScroll: true,
                            onStart: () => setProcessing(true),
                            onSuccess: onDone,
                            onFinish: () => setProcessing(false),
                        })
                    }
                >
                    <Unlink size={16} aria-hidden="true" />
                    Disconnect
                </Button>
                <Button variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </div>
    );
}

function SetupHint({ setup }: { setup: Setup[] }) {
    return (
        <PageSection title="Setup" lead="No service is configured on this server. Only instance admins see this.">
            {setup.map((s) => (
                <div key={s.name} className="flex min-w-0 flex-col gap-3">
                    <p className="min-w-0">
                        To offer {s.name}, create an OAuth client for it with this redirect URI, then set{' '}
                        {s.variables.map((v, i) => (
                            <Fragment key={v}>
                                {i > 0 && ' and '}
                                <code className="font-mono font-semibold wrap-break-word">{v}</code>
                            </Fragment>
                        ))}{' '}
                        and restart the server.
                    </p>
                    <div className="md:max-w-xl">
                        <CopyValue caption="Redirect URI" label="redirect URI" value={s.redirect_uri} />
                    </div>
                </div>
            ))}
        </PageSection>
    );
}
