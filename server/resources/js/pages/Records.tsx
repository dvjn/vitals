import { Link } from '@inertiajs/react';
import { ArrowLeft } from 'lucide-react';
import { buttonClass } from '@/components/ui/button';
import { card, focusRing } from '@/components/ui/styles';
import { type Column, row, Table } from '@/components/ui/table';
import { fullDate, stampIn } from '@/components/warehouse/time';
import { dayHref, sourceLabel } from '@/components/warehouse/types';
import { AppShell } from '@/layouts/AppShell';
import type { Paged } from '@/types';

/** One stored revision of a record, as the raw store holds it. */
interface Stored {
    id: number;
    external_id: string;
    revision: number;
    deleted: boolean;
    recorded_at: string | null;
    created_at: string;
    payload: unknown;
}

interface Props {
    source: string;
    kind: string;
    /** The day whose rows these are, or empty for the whole kind. */
    day: string;
    timezone: string;
    rows: Paged<Stored>;
}

/** The most fields a kind's rows can have and still show a column each. */
const columnLimit = 6;

const flat = (payload: unknown): payload is Record<string, string | number | boolean | null> =>
    payload != null &&
    typeof payload === 'object' &&
    !Array.isArray(payload) &&
    Object.values(payload).every((v) => v == null || typeof v !== 'object');

/** The fields to show as columns: every field, when each row is a few plain values. */
function columnsOf(rows: Stored[]): string[] | null {
    const live = rows.filter((r) => !r.deleted);
    if (live.length === 0 || !live.every((r) => flat(r.payload))) return null;
    const names = [...new Set(live.flatMap((r) => Object.keys(r.payload as object)))];
    return names.length <= columnLimit ? names : null;
}

export default function Records({ source, kind, day, timezone, rows }: Props) {
    const stamp = stampIn(timezone);
    const fields = columnsOf(rows.data);
    const head: Column[] = [
        'Recorded',
        { label: 'Rev', className: '' },
        ...(fields ?? ['Payload']),
        { label: 'Record', className: 'max-lg:hidden' },
    ];
    return (
        <AppShell title="Records">
            <div className="flex min-w-0 flex-col gap-2 py-4">
                <section className={`flex min-w-0 flex-col gap-3 ${card}`}>
                    <Link
                        href={day ? dayHref(day) : '/records'}
                        className={`flex items-center gap-1 self-start type-label hover:text-fg ${focusRing}`}
                    >
                        <ArrowLeft size={14} /> {day ? 'Day' : 'Kinds'}
                    </Link>
                    <div className="flex min-w-0 flex-col gap-1">
                        <h2 className="font-mono text-xl font-semibold break-all">{kind}</h2>
                        <p className="text-mute">
                            {sourceLabel[source] ?? source} ·{' '}
                            {day
                                ? `rows recorded on ${fullDate(day)}, oldest first`
                                : 'every row, latest recorded first'}{' '}
                            · every revision as stored · times in {timezone.replaceAll('_', ' ')}
                        </p>
                    </div>
                </section>
                <section className={`flex min-w-0 flex-col gap-4 ${card}`}>
                    <Table head={head} empty={rows.data.length ? undefined : 'No rows.'}>
                        {rows.data.map((r) => (
                            <tr key={r.id} className={`${row} align-top`}>
                                <td className="py-2 pr-4 whitespace-nowrap">
                                    {r.recorded_at ? stamp(r.recorded_at) : '–'}
                                </td>
                                <td className="py-2 pr-4">{r.revision}</td>
                                {r.deleted ? (
                                    <td colSpan={fields?.length ?? 1} className="py-2 pr-4 text-danger">
                                        Deleted
                                    </td>
                                ) : fields ? (
                                    fields.map((name) => (
                                        <td key={name} className="py-2 pr-4 break-words">
                                            {String(
                                                (r.payload as Record<string, string | number | boolean | null>)[name] ??
                                                    '',
                                            )}
                                        </td>
                                    ))
                                ) : (
                                    <td className="py-2 pr-4">
                                        <code className="block max-h-48 min-w-64 overflow-auto font-mono text-xs break-all">
                                            {JSON.stringify(r.payload)}
                                        </code>
                                    </td>
                                )}
                                <td className="py-2 font-mono text-xs text-mute max-lg:hidden" title={r.external_id}>
                                    {r.external_id.length > 14 ? `${r.external_id.slice(0, 14)}…` : r.external_id}
                                </td>
                            </tr>
                        ))}
                    </Table>
                    {rows.last_page > 1 && (
                        <nav aria-label="Pages" className="flex flex-wrap items-center gap-3">
                            <span className="text-mute">
                                {rows.from?.toLocaleString()}–{rows.to?.toLocaleString()} of{' '}
                                {rows.total.toLocaleString()}
                            </span>
                            <span className="flex gap-2">
                                <Step href={rows.prev_page_url}>Previous</Step>
                                <Step href={rows.next_page_url}>Next</Step>
                            </span>
                        </nav>
                    )}
                </section>
            </div>
        </AppShell>
    );
}

function Step({ href, children }: { href: string | null; children: string }) {
    if (!href) {
        return (
            <span aria-disabled="true" className={`${buttonClass('secondary')} cursor-default opacity-50`}>
                {children}
            </span>
        );
    }
    return (
        <Link href={href} only={['rows']} preserveState className={buttonClass('secondary')}>
            {children}
        </Link>
    );
}
