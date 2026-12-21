import { router, useForm, usePage } from '@inertiajs/react';
import { Ellipsis, KeyRound, Shield, ShieldOff, Trash } from 'lucide-react';
import { Fragment, useState } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { adminSection } from '@/components/shell/sections';
import { Button, IconButton } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { Menu, type MenuAction } from '@/components/ui/menu';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged, SharedProps } from '@/types';

interface Account {
    id: number;
    name: string;
    email: string;
    admin: boolean;
    password: boolean;
    sso: boolean;
}

interface Props {
    users: Paged<Account>;
    q: string;
    me: number;
}

const only = ['users'];
const head = ['Name', 'Email', 'Sign-in', ''];

const badge =
    'ml-2 inline-flex h-5 items-center rounded-sm px-1.5 font-display text-xs font-bold tracking-wider uppercase';

/** What's open under a row: a form or a confirmation, or a refusal from the server. */
type Open = { id: number; kind: 'password' | 'remove' } | { id: number; kind: 'failed'; message: string };

export default function Users({ users, q, me }: Props) {
    const { passwords } = usePage<SharedProps>().props;
    const [open, setOpen] = useState<Open | null>(null);
    const fail = (u: Account) => (e: Record<string, string>) =>
        setOpen({ id: u.id, kind: 'failed', message: Object.values(e).join(' ') });
    const setAdmin = (u: Account, admin: boolean) => {
        setOpen(null);
        router.patch(`/admin/users/${u.id}`, { admin }, { preserveScroll: true, onError: fail(u) });
    };
    const actions = (u: Account): MenuAction[] => {
        const admin = {
            label: u.admin ? 'Remove Admin' : 'Make Admin',
            icon: u.admin ? ShieldOff : Shield,
            onSelect: () => setAdmin(u, !u.admin),
        };
        if (u.id === me) return [admin];
        return [
            ...(passwords
                ? [{ label: 'Set Password', icon: KeyRound, onSelect: () => setOpen({ id: u.id, kind: 'password' }) }]
                : []),
            admin,
            {
                label: 'Remove',
                icon: Trash,
                danger: true,
                separated: true,
                onSelect: () => setOpen({ id: u.id, kind: 'remove' }),
            },
        ];
    };
    return (
        <AppShell section={adminSection} keys={[searchKey]}>
            <PageBody>
                <PageSection title="Add User">
                    <NewUser passwords={passwords} />
                </PageSection>
                <PageSection>
                    <ListSearch q={q} only={only} label="Search users" />
                    <Table head={head} empty={users.data.length ? undefined : emptyText(q, 'No users.')}>
                        {users.data.map((u) => (
                            <Fragment key={u.id}>
                                <tr className={row}>
                                    <td className="pr-4 whitespace-nowrap">
                                        {u.name}
                                        {u.admin && <span className={`${badge} bg-accent text-on-accent`}>Admin</span>}
                                        {u.id === me && <span className={`${badge} bg-soft text-mute`}>You</span>}
                                    </td>
                                    <td className="pr-4 text-mute">{u.email}</td>
                                    <td className="pr-4 whitespace-nowrap text-mute">
                                        {[u.password && 'Password', u.sso && 'OIDC'].filter(Boolean).join(', ') ||
                                            'OIDC only'}
                                    </td>
                                    <td className="w-px text-right">
                                        <Menu
                                            trigger={
                                                <IconButton label={`Actions for ${u.name}`}>
                                                    <Ellipsis size={16} aria-hidden="true" />
                                                </IconButton>
                                            }
                                            actions={actions(u)}
                                        />
                                    </td>
                                </tr>
                                {open?.id === u.id && (
                                    <tr>
                                        <td colSpan={head.length} className="py-2">
                                            {open.kind === 'failed' ? (
                                                <p role="alert" className="text-danger">
                                                    {open.message}
                                                </p>
                                            ) : open.kind === 'password' ? (
                                                <SetPassword user={u} onDone={() => setOpen(null)} />
                                            ) : (
                                                <Remove user={u} onDone={() => setOpen(null)} onError={fail(u)} />
                                            )}
                                        </td>
                                    </tr>
                                )}
                            </Fragment>
                        ))}
                    </Table>
                    <Pager page={users} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

function NewUser({ passwords }: { passwords: boolean }) {
    const form = useForm({ name: '', email: '', password: '' });
    return (
        <form
            className="flex flex-wrap items-start gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing)
                    form.post('/admin/users', { preserveScroll: true, onSuccess: () => form.reset() });
            }}
        >
            <div className="w-full md:w-44">
                <Field label="Name" error={form.errors.name}>
                    <TextInput value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} />
                </Field>
            </div>
            <div className="w-full md:w-52">
                <Field label="Email" error={form.errors.email}>
                    <TextInput
                        type="email"
                        value={form.data.email}
                        onChange={(e) => form.setData('email', e.target.value)}
                    />
                </Field>
            </div>
            {passwords && (
                <div className="w-full md:w-44">
                    <Field
                        label="Password (optional)"
                        hint="Blank signs in with OIDC only."
                        error={form.errors.password}
                    >
                        <TextInput
                            type="password"
                            autoComplete="new-password"
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                        />
                    </Field>
                </div>
            )}
            <Button type="submit" variant="primary" disabled={form.processing} className="md:mt-6">
                Add User
            </Button>
        </form>
    );
}

function SetPassword({ user, onDone }: { user: Account; onDone: () => void }) {
    const form = useForm({ password: '' });
    return (
        <form
            className="flex flex-wrap items-start gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing)
                    form.put(`/admin/users/${user.id}/password`, { preserveScroll: true, onSuccess: onDone });
            }}
        >
            <div className="w-full md:w-64">
                <Field
                    label={`New password for ${user.name}`}
                    hint="Signs them out everywhere."
                    error={form.errors.password}
                >
                    <TextInput
                        type="password"
                        autoComplete="new-password"
                        autoFocus
                        value={form.data.password}
                        onChange={(e) => form.setData('password', e.target.value)}
                    />
                </Field>
            </div>
            <div className="flex gap-2 md:mt-6">
                <Button type="submit" variant="primary" disabled={form.processing}>
                    Set Password
                </Button>
                <Button variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

function Remove({
    user,
    onDone,
    onError,
}: {
    user: Account;
    onDone: () => void;
    onError: (e: Record<string, string>) => void;
}) {
    const [processing, setProcessing] = useState(false);
    return (
        <div className="flex flex-wrap items-center gap-3">
            <span>
                Remove <span className="font-semibold">{user.name}</span> and everything theirs?
            </span>
            <div className="flex gap-2">
                <Button
                    variant="danger"
                    disabled={processing}
                    onClick={() =>
                        router.delete(`/admin/users/${user.id}`, {
                            preserveScroll: true,
                            onStart: () => setProcessing(true),
                            onSuccess: onDone,
                            onError,
                            onFinish: () => setProcessing(false),
                        })
                    }
                >
                    <Trash size={16} aria-hidden="true" />
                    Remove
                </Button>
                <Button variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </div>
    );
}
