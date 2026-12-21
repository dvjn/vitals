import { useForm, usePoll } from '@inertiajs/react';
import { formatFileSize } from '@ui-sdk/react/file-input';
import { Fragment, useEffect } from 'react';
import { emptyText, ListSearch, Pager, searchKey } from '@/components/ListTools';
import { PageBody, PageSection } from '@/components/PageBody';
import { Button } from '@/components/ui/button';
import { Field } from '@/components/ui/field';
import { FileDrop } from '@/components/ui/file-drop';
import { Segmented } from '@/components/ui/segmented';
import { row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';
import type { Paged } from '@/types';

type Kind = 'strava' | 'google-takeout';
type Status = 'queued' | 'running' | 'done' | 'failed';

interface Import {
    id: number;
    kind: Kind;
    name: string;
    size: number;
    status: Status;
    created: number;
    updated: number;
    deleted: number;
    unchanged: number;
    skipped: number;
    error: string | null;
    created_at: string;
}

interface Props {
    imports: Paged<Import>;
    q: string;
}

const only = ['imports'];
const head = ['Archive', 'Uploaded', 'Status', 'Records', 'Skipped'];

const kinds: { value: Kind; label: string }[] = [
    { value: 'strava', label: 'Strava' },
    { value: 'google-takeout', label: 'Google Takeout' },
];

const hints: Record<Kind, string> = {
    strava: 'The zip from Strava’s “Download your account”, with activities.csv and the original activity files.',
    'google-takeout':
        'A zip from Google Takeout of Google Health, Fitbit or Fit. Each part of a split Takeout is its own import.',
};

const badge = 'inline-flex h-5 items-center rounded-sm px-1.5 font-display text-xs font-bold tracking-wider uppercase';

const statuses: Record<Status, { label: string; look: string }> = {
    queued: { label: 'Queued', look: 'bg-soft text-mute' },
    running: { label: 'Reading', look: 'bg-accent-soft text-accent-text' },
    done: { label: 'Done', look: 'bg-accent text-on-accent' },
    failed: { label: 'Failed', look: 'bg-soft text-danger' },
};

const uploaded = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

export default function Imports({ imports, q }: Props) {
    const busy = imports.data.some((i) => i.status === 'queued' || i.status === 'running');
    const { start, stop } = usePoll(2000, { only }, { autoStart: false });
    useEffect(() => {
        if (busy) start();
        else stop();
        return stop;
    }, [busy, start, stop]);

    return (
        <AppShell title="Imports" keys={[searchKey]}>
            <PageBody>
                <PageSection
                    title="New Import"
                    lead="An archive a source exported. Reading it again only adds what changed."
                >
                    <NewImport />
                </PageSection>
                <PageSection>
                    <ListSearch q={q} only={only} label="Search imports" />
                    <Table head={head} empty={imports.data.length ? undefined : emptyText(q, 'No imports.')}>
                        {imports.data.map((i) => (
                            <Fragment key={i.id}>
                                <tr className={row}>
                                    <td className="max-w-56 py-2 pr-4">
                                        <div className="truncate font-semibold">{i.name}</div>
                                        <div className="text-meta text-mute">
                                            {kinds.find((k) => k.value === i.kind)?.label ?? i.kind} ·{' '}
                                            {formatFileSize(i.size)}
                                        </div>
                                    </td>
                                    <td className="pr-4 whitespace-nowrap text-mute">
                                        {uploaded.format(new Date(i.created_at))}
                                    </td>
                                    <td className="pr-4">
                                        <span className={`${badge} ${statuses[i.status].look}`}>
                                            {statuses[i.status].label}
                                        </span>
                                    </td>
                                    <td className="pr-4 whitespace-nowrap tabular-nums">
                                        <Counts imp={i} />
                                    </td>
                                    <td className="pr-4 tabular-nums text-mute">{i.skipped}</td>
                                </tr>
                                {i.error && (
                                    <tr className="border-b border-line">
                                        <td colSpan={head.length} className="pb-2 text-danger">
                                            {i.error}
                                        </td>
                                    </tr>
                                )}
                            </Fragment>
                        ))}
                    </Table>
                    <Pager page={imports} q={q} only={only} />
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

/** What reading the archive did to the raw store, leaving out what it didn't do. */
function Counts({ imp }: { imp: Import }) {
    const parts = [
        [imp.created, 'new'],
        [imp.updated, 'changed'],
        [imp.deleted, 'deleted'],
        [imp.unchanged, 'same'],
    ].filter(([n]) => n) as [number, string][];
    if (!parts.length) return <span className="text-mute">—</span>;
    return (
        <span className="flex gap-3">
            {parts.map(([n, label]) => (
                <span key={label}>
                    <span className="font-semibold">{n.toLocaleString()}</span>{' '}
                    <span className="text-mute">{label}</span>
                </span>
            ))}
        </span>
    );
}

function NewImport() {
    const form = useForm<{ kind: Kind; archive: File | null }>({ kind: 'strava', archive: null });
    return (
        <form
            className="flex flex-col gap-4 md:max-w-md"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/imports', { preserveScroll: true, onSuccess: () => form.reset() });
            }}
        >
            <Field label="Source" hint={hints[form.data.kind]} error={form.errors.kind}>
                <Segmented value={form.data.kind} options={kinds} onChange={(kind) => form.setData('kind', kind)} />
            </Field>
            <Field label="Archive" error={form.errors.archive}>
                <FileDrop
                    file={form.data.archive}
                    accept={['.zip', 'application/zip']}
                    prompt="Drop the zip here."
                    disabled={form.processing}
                    onChange={(archive) => form.setData('archive', archive)}
                />
            </Field>
            <div className="flex items-center gap-3">
                <Button type="submit" variant="primary" disabled={form.processing || !form.data.archive}>
                    Import
                </Button>
                {form.progress && (
                    <span className="text-mute tabular-nums" role="status">
                        Uploading {form.progress.percentage ?? 0}%
                    </span>
                )}
            </div>
        </form>
    );
}
