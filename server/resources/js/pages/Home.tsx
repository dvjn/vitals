import { Link } from '@inertiajs/react';
import { ArrowRight, ChevronDown } from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { RouteSketch, Trace } from '@/components/activity/charts';
import { type Activity, dateTime, day, duration, kindFill, km, sportName } from '@/components/activity/format';
import { buttonClass } from '@/components/ui/button';
import { card, focusRing } from '@/components/ui/styles';
import { type Column, row, Table } from '@/components/ui/table';
import { AppShell } from '@/layouts/AppShell';

/** How many records of one kind the warehouse holds from a source. */
interface RawKind {
    source: string;
    kind: string;
    /** Records whose latest revision is current. */
    records: number;
    /** Records whose latest revision deleted them. */
    deleted: number;
    /** Every revision stored, current or not. */
    revisions: number;
    latest_recorded_at: string | null;
}

interface LastImport {
    kind: string;
    name: string;
    status: string;
    created_at: string;
}

interface Props {
    kinds: RawKind[];
    /** Each source's latest import. */
    imports: LastImport[];
    /** The latest activities, newest first, with their routes and series. */
    recent: Activity[];
}

const sourceLabel: Record<string, string> = { strava: 'Strava', 'google-takeout': 'Google Takeout' };

export default function Home({ kinds, imports, recent }: Props) {
    const latest = recent[0];
    if (!latest && kinds.length === 0) {
        return (
            <AppShell title="Home">
                <div className="py-4">
                    <section className={`flex max-w-xl flex-col items-start gap-4 ${card}`}>
                        <h2 className="type-display text-2xl">No records</h2>
                        <p className="text-mute">
                            Import a Strava archive, activity files or a Google Takeout to fill the warehouse.
                        </p>
                        <Link href="/imports" className={buttonClass('primary')}>
                            Go to Imports
                        </Link>
                    </section>
                </div>
            </AppShell>
        );
    }
    return (
        <AppShell title="Home">
            <div className="grid min-w-0 grid-cols-1 gap-2 py-4 lg:grid-cols-3">
                {latest && (
                    <>
                        <Latest activity={latest} className="lg:col-span-2" />
                        <section className={`flex min-w-0 flex-col gap-5 ${card}`}>
                            <Series activity={latest} />
                        </section>
                    </>
                )}
                <Warehouse kinds={kinds} imports={imports} className="lg:col-span-3" />
                <Timeline activities={recent} className="lg:col-span-3" />
            </div>
        </AppShell>
    );
}

function Label({ children, className = '' }: { children: ReactNode; className?: string }) {
    return <div className={`type-label ${className}`}>{children}</div>;
}

/** A number in display type with its unit beside it. */
function Num({ value, unit, className = '' }: { value: string; unit?: string; className?: string }) {
    return (
        <span className={`type-display whitespace-nowrap ${className}`}>
            {value}
            {unit && <span className="ml-1 font-display text-[0.45em] font-bold not-italic opacity-60">{unit}</span>}
        </span>
    );
}

/** The summary values a file holds, in the order the page shows them. */
function facts(a: Activity): [string, string, string?][] {
    const bpm = (v: number | null) => (v == null ? '–' : String(v));
    return [
        ['Moving', duration(a.timer_seconds)],
        ['Elapsed', duration(a.elapsed_seconds)],
        ['Avg HR', bpm(a.avg_heart_rate), a.avg_heart_rate == null ? undefined : 'bpm'],
        ['Max HR', bpm(a.max_heart_rate), a.max_heart_rate == null ? undefined : 'bpm'],
        ['Climb', a.ascent_m == null ? '–' : String(Math.round(a.ascent_m)), a.ascent_m == null ? undefined : 'm'],
    ];
}

function Latest({ activity: a, className }: { activity: Activity; className: string }) {
    return (
        <section
            className={`relative flex min-w-0 flex-col gap-4 cut-corner rounded-card bg-accent p-4 text-on-accent sm:p-5 ${className}`}
        >
            <div className="min-w-0 max-sm:pr-24">
                <Label className="text-on-accent/70">
                    Latest · {sportName(a)} · {dateTime(a.start_time)}
                </Label>
                <h2 className="mt-1 truncate type-display text-3xl sm:text-4xl">{a.name}</h2>
            </div>
            <div className="mt-auto flex min-w-0 items-end gap-4">
                <div className="flex min-w-0 flex-1 flex-col gap-4">
                    <Num value={km(a.distance_m)} unit="km" className="text-7xl leading-[0.9] sm:text-8xl" />
                    <div className="grid grid-cols-3 gap-x-4 gap-y-3 border-t-2 border-on-accent pt-3 sm:grid-cols-5">
                        {facts(a).map(([label, value, unit]) => (
                            <div key={label} className="min-w-0">
                                <Label className="text-on-accent/70">{label}</Label>
                                <Num value={value} unit={unit} className="text-2xl" />
                            </div>
                        ))}
                    </div>
                </div>
                <RouteSketch
                    route={a.route}
                    behind="var(--accent)"
                    className="size-28 flex-none max-sm:absolute max-sm:top-3 max-sm:right-3 max-sm:size-20 sm:size-48 lg:size-56"
                />
            </div>
        </section>
    );
}

/** An activity's heart rate and speed over its time, as downsampled from its file. */
function Series({ activity: a }: { activity: Activity }) {
    const hr = a.heart_rate && a.heart_rate.length > 1 ? a.heart_rate : null;
    const speed = a.speed && a.speed.length > 1 ? a.speed : null;
    return (
        <>
            {hr ? (
                <Chart
                    label="Heart rate"
                    unit="bpm"
                    values={hr}
                    show={(v) => String(Math.round(v))}
                    className="text-hr"
                />
            ) : (
                <Missing label="Heart rate" />
            )}
            {speed ? (
                <Chart
                    label="Speed"
                    unit="km/h"
                    values={speed}
                    show={(v) => (v * 3.6).toFixed(1)}
                    className="text-accent-text"
                />
            ) : (
                <Missing label="Speed" />
            )}
            <div className="mt-auto flex flex-col gap-1">
                <div className="flex justify-between type-label text-[0.6875rem]">
                    <span>0:00</span>
                    <span>{duration(a.elapsed_seconds ?? a.timer_seconds)}</span>
                </div>
                <p className="text-meta text-mute">
                    Each point is the average of an equal slice of the activity’s time.
                </p>
            </div>
        </>
    );
}

function Chart({
    label,
    unit,
    values,
    show,
    className,
}: {
    label: string;
    unit: string;
    values: number[];
    show: (v: number) => string;
    className: string;
}) {
    return (
        <div className="flex flex-col gap-1.5">
            <Label>{label}</Label>
            <div className="flex gap-2">
                <Trace values={values} className={`h-24 min-w-0 flex-1 ${className}`} />
                <div className="flex w-16 flex-none flex-col justify-between text-right text-meta text-mute">
                    <span>
                        {show(Math.max(...values))} {unit}
                    </span>
                    <span>
                        {show(Math.min(...values))} {unit}
                    </span>
                </div>
            </div>
        </div>
    );
}

function Missing({ label }: { label: string }) {
    return (
        <div className="flex flex-col gap-1.5">
            <Label>{label}</Label>
            <p className="text-mute">Not in the file.</p>
        </div>
    );
}

const kindColumns: Column[] = [
    'Kind',
    'Records',
    { label: 'Deleted', className: 'max-sm:hidden' },
    { label: 'Revisions', className: 'max-sm:hidden' },
    'Latest recorded',
];

/** What the warehouse holds, by source and kind, with each source's latest import. */
function Warehouse({ kinds, imports, className }: { kinds: RawKind[]; imports: LastImport[]; className: string }) {
    const sources = [...new Set([...kinds.map((k) => k.source), ...imports.map((i) => i.kind)])];
    return (
        <section className={`flex min-w-0 flex-col gap-5 ${card} ${className}`}>
            <div className="flex items-center justify-between gap-3">
                <h2 className="type-display text-2xl">Warehouse</h2>
                <Link href="/imports" className={`flex items-center gap-1 type-label hover:text-fg ${focusRing}`}>
                    Imports <ArrowRight size={14} />
                </Link>
            </div>
            {sources.map((source) => {
                const last = imports.find((i) => i.kind === source);
                const of = kinds.filter((k) => k.source === source);
                return (
                    <div key={source} className="flex min-w-0 flex-col gap-2">
                        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                            <h3 className="type-display text-xl">{sourceLabel[source] ?? source}</h3>
                            {last && (
                                <span className="text-meta text-mute">
                                    Last import {last.name} · {last.status} · {dateTime(last.created_at)}
                                </span>
                            )}
                        </div>
                        <Table head={kindColumns} empty={of.length ? undefined : 'No records.'}>
                            {of.map((k) => (
                                <tr key={k.kind} className={row}>
                                    <td className="pr-4 font-mono text-meta">{k.kind}</td>
                                    <td className="pr-4">{k.records.toLocaleString()}</td>
                                    <td className="pr-4 max-sm:hidden">{k.deleted.toLocaleString()}</td>
                                    <td className="pr-4 max-sm:hidden">{k.revisions.toLocaleString()}</td>
                                    <td className="whitespace-nowrap">
                                        {k.latest_recorded_at ? day(k.latest_recorded_at) : '–'}
                                    </td>
                                </tr>
                            ))}
                        </Table>
                    </div>
                );
            })}
        </section>
    );
}

/** The latest activities; each opens to its route and series. */
function Timeline({ activities, className }: { activities: Activity[]; className: string }) {
    const [open, setOpen] = useState<string | null>(null);
    return (
        <section className={`flex min-w-0 flex-col gap-2 ${card} ${className}`}>
            <h2 className="type-display text-2xl">Recent activities</h2>
            {activities.length === 0 && <p className="text-mute">No activity files.</p>}
            <ul className="flex flex-col">
                {activities.map((a) => {
                    const expanded = open === a.id;
                    return (
                        <li key={a.id} className="border-t border-line first:border-t-0">
                            <button
                                type="button"
                                aria-expanded={expanded}
                                onClick={() => setOpen(expanded ? null : a.id)}
                                className={`flex w-full min-w-0 items-center gap-3 rounded-control py-2.5 text-left hover:bg-soft ${focusRing}`}
                            >
                                <span className="flex size-12 flex-none items-center justify-center rounded-control bg-soft">
                                    <RouteSketch
                                        route={a.route}
                                        strokeWidth={2}
                                        ends={false}
                                        className="size-11 text-fg"
                                    />
                                </span>
                                <span className="min-w-0 flex-1">
                                    <span className="flex items-center gap-2">
                                        <span className={`size-2 flex-none slant ${kindFill[a.kind]}`} />
                                        <span className="truncate font-semibold">{a.name}</span>
                                    </span>
                                    <span className="block truncate text-meta text-mute capitalize">
                                        {sportName(a)} · {dateTime(a.start_time)}
                                    </span>
                                </span>
                                <Stat label="Distance" value={km(a.distance_m)} unit="km" />
                                <Stat label="Moving" value={duration(a.timer_seconds)} className="max-sm:hidden" />
                                <Stat
                                    label="Avg HR"
                                    value={a.avg_heart_rate == null ? '–' : String(a.avg_heart_rate)}
                                    className="max-md:hidden"
                                />
                                <ChevronDown
                                    size={16}
                                    className={`flex-none text-mute transition-transform motion-reduce:transition-none ${expanded ? 'rotate-180' : ''}`}
                                />
                            </button>
                            {expanded && (
                                <div className="flex flex-col gap-4 pt-2 pb-4 md:flex-row">
                                    <div className="flex flex-none flex-col gap-3 md:w-48">
                                        <div className="flex aspect-square items-center justify-center rounded-control bg-soft text-fg max-md:max-w-48">
                                            <RouteSketch route={a.route} className="size-full" behind="var(--soft)" />
                                        </div>
                                        <dl className="grid grid-cols-3 gap-x-3 gap-y-2 md:grid-cols-2">
                                            {facts(a).map(([label, value, unit]) => (
                                                <div key={label}>
                                                    <dt className="type-label text-[0.6875rem]">{label}</dt>
                                                    <dd>
                                                        <Num value={value} unit={unit} className="text-lg" />
                                                    </dd>
                                                </div>
                                            ))}
                                        </dl>
                                    </div>
                                    <div className="flex min-w-0 flex-1 flex-col gap-5">
                                        <Series activity={a} />
                                    </div>
                                </div>
                            )}
                        </li>
                    );
                })}
            </ul>
        </section>
    );
}

function Stat({
    label,
    value,
    unit,
    className = '',
}: {
    label: string;
    value: string;
    unit?: string;
    className?: string;
}) {
    return (
        <span className={`block w-20 flex-none text-right ${className}`}>
            <span className="block type-label text-[0.6875rem]">{label}</span>
            <Num value={value} unit={unit} className="text-xl" />
        </span>
    );
}
