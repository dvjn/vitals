import { Link } from '@inertiajs/react';
import { ArrowRight } from 'lucide-react';
import { useMemo, useState } from 'react';
import { dateTime } from '@/components/activity/format';
import { TextInput } from '@/components/ui/field';
import { card, focusRing } from '@/components/ui/styles';
import { monthOf, monthStart } from './time';
import { recordsHref, sourceLabel, type Stock } from './types';

export interface LastImport {
    kind: string;
    name: string;
    status: string;
    created_at: string;
}

/** The first and last months any of the kinds has rows in, as months since year 0. */
function extent(stock: Stock[]): [number, number] | null {
    const months = stock.flatMap((s) => (s.months.length ? [s.months[0][0], s.months[s.months.length - 1][0]] : []));
    return months.length ? [Math.min(...months), Math.max(...months)] : null;
}

const monthYear = new Intl.DateTimeFormat(undefined, { month: 'short', year: 'numeric', timeZone: 'UTC' });
const monthLabel = (month: number) => monthYear.format(new Date(`${monthStart(month)}T12:00:00Z`));
const short = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
const dayOf = (iso: string | null) => (iso ? short.format(new Date(iso)) : '–');

/**
 * Months as cells on one time axis, darker the more rows were recorded in the
 * month, on a scale of the strip's own busiest month. Pointing at a month and
 * clicking opens its first day.
 */
function Strip({
    months,
    from,
    to,
    marked,
    onPick,
    label,
    className = 'h-3',
}: {
    months: Map<number, number>;
    from: number;
    to: number;
    /** The month to mark, as months since year 0. */
    marked?: number;
    onPick?: (date: string) => void;
    label: string;
    className?: string;
}) {
    const count = to - from + 1;
    const most = Math.max(1, ...months.values());
    const scale = Math.log(most + 1);
    return (
        <svg
            viewBox={`0 0 ${count} 10`}
            preserveAspectRatio="none"
            role="img"
            aria-label={label}
            className={`w-full min-w-0 ${onPick ? 'cursor-pointer' : ''} ${className}`}
            onClick={(e) => {
                if (!onPick) return;
                const box = e.currentTarget.getBoundingClientRect();
                const at = Math.min(count - 1, Math.max(0, Math.floor(((e.clientX - box.left) / box.width) * count)));
                onPick(monthStart(from + at));
            }}
        >
            <rect width={count} height="10" fill="var(--soft)" />
            {[...months].map(([month, rows]) => (
                <rect
                    key={month}
                    x={month - from}
                    width="1.02"
                    height="10"
                    fill="currentColor"
                    opacity={0.3 + 0.7 * (Math.log(rows + 1) / scale)}
                >
                    <title>{`${monthLabel(month)}: ${rows.toLocaleString()} rows`}</title>
                </rect>
            ))}
            {marked != null && marked >= from && marked <= to && (
                <rect
                    x={marked - from}
                    width="1"
                    height="10"
                    fill="none"
                    stroke="var(--accent-text)"
                    strokeWidth="0.5"
                />
            )}
        </svg>
    );
}

/** The years a strip spans, each a link to its first day with the strip's months under it. */
function Years({ from, to, onPick }: { from: number; to: number; onPick: (date: string) => void }) {
    const count = to - from + 1;
    const years: number[] = [];
    for (let y = Math.ceil(from / 12); y * 12 <= to; y++) years.push(y);
    const every = years.length > 8 ? 2 : 1;
    return (
        <div className="relative h-5">
            {years.map((y, i) => (
                <button
                    key={y}
                    type="button"
                    onClick={() => onPick(`${y}-01-01`)}
                    aria-label={`Open January ${y}`}
                    className={`absolute top-0 cursor-pointer border-l border-line-strong pl-1 font-display text-xs font-bold text-mute hover:text-fg ${focusRing} ${i % every ? 'max-sm:hidden' : ''}`}
                    style={{ left: `${((y * 12 - from) / count) * 100}%` }}
                >
                    {y}
                </button>
            ))}
        </div>
    );
}

const merged = (stock: Stock[]) => {
    const months = new Map<number, number>();
    for (const s of stock) for (const [month, rows] of s.months) months.set(month, (months.get(month) ?? 0) + rows);
    return months;
};

/**
 * The whole warehouse on one time axis: a strip of months a source, with the
 * month of the day in view marked.
 */
export function Coverage({
    stock,
    selected,
    onPick,
}: {
    stock: Stock[] | undefined;
    selected: string;
    onPick: (date: string) => void;
}) {
    const span = stock ? extent(stock) : null;
    const sources = stock ? [...new Set(stock.map((s) => s.source))] : [];
    return (
        <section className={`flex min-w-0 flex-col gap-3 ${card}`} aria-label="Warehouse">
            <div className="flex items-center justify-between gap-3">
                <h2 className="type-display text-2xl">Warehouse</h2>
                <a href="#kinds" className={`flex items-center gap-1 type-label hover:text-fg ${focusRing}`}>
                    All kinds <ArrowRight size={14} />
                </a>
            </div>
            {!stock ? (
                <p className="text-mute" aria-busy="true">
                    Counting records…
                </p>
            ) : !span ? (
                <p className="text-mute">No dated records.</p>
            ) : (
                <>
                    <div className="flex flex-col gap-3">
                        {sources.map((source) => {
                            const of = stock.filter((s) => s.source === source);
                            const records = of.reduce((n, s) => n + s.records, 0);
                            return (
                                <div key={source} className="flex min-w-0 flex-col gap-1">
                                    <div className="flex items-baseline justify-between gap-3">
                                        <span className="type-label text-fg">{sourceLabel[source] ?? source}</span>
                                        <span className="text-meta text-mute">
                                            {records.toLocaleString()} records · {of.length} kinds
                                        </span>
                                    </div>
                                    <Strip
                                        months={merged(of)}
                                        from={span[0]}
                                        to={span[1]}
                                        marked={monthOf(selected)}
                                        onPick={onPick}
                                        label={`${sourceLabel[source] ?? source}: rows recorded by month, ${monthLabel(span[0])} to ${monthLabel(span[1])}`}
                                        className="h-5 text-fg"
                                    />
                                </div>
                            );
                        })}
                        <Years from={span[0]} to={span[1]} onPick={onPick} />
                    </div>
                    <p className="mt-auto text-meta text-mute">
                        A cell is a month, darker the more rows were recorded in it. The outlined month is the day in
                        view.
                    </p>
                </>
            )}
        </section>
    );
}

/** Every kind the warehouse holds, by source: its counts, its first and latest records, and its months. */
export function Inventory({
    stock,
    imports,
    selected,
    onPick,
}: {
    stock: Stock[] | undefined;
    imports: LastImport[];
    selected: string;
    onPick: (date: string) => void;
}) {
    const [q, setQ] = useState('');
    const span = useMemo(() => (stock ? extent(stock) : null), [stock]);
    const sources = [...new Set([...(stock ?? []).map((s) => s.source), ...imports.map((i) => i.kind)])];
    const want = q.trim().toLowerCase();
    return (
        <section id="kinds" className={`flex min-w-0 scroll-mt-4 flex-col gap-5 ${card}`} aria-label="Kinds">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="type-display text-2xl">Kinds</h2>
                <div className="flex w-full items-center gap-4 sm:w-auto">
                    <TextInput
                        type="search"
                        aria-label="Filter kinds"
                        placeholder="Filter kinds"
                        value={q}
                        onChange={(e) => setQ(e.target.value)}
                        className="sm:w-56"
                    />
                    <Link
                        href="/imports"
                        className={`flex flex-none items-center gap-1 type-label hover:text-fg ${focusRing}`}
                    >
                        Imports <ArrowRight size={14} />
                    </Link>
                </div>
            </div>
            {!stock && (
                <p className="text-mute" aria-busy="true">
                    Counting records…
                </p>
            )}
            {sources.map((source) => {
                const last = imports.find((i) => i.kind === source);
                const all = (stock ?? []).filter((s) => s.source === source);
                const of = all.filter((s) => s.kind.toLowerCase().includes(want));
                return (
                    <div key={source} className="flex min-w-0 flex-col gap-1">
                        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                            <h3 className="type-display text-xl">{sourceLabel[source] ?? source}</h3>
                            {last && (
                                <span className="min-w-0 truncate text-meta text-mute">
                                    Last import {last.name} · {last.status} · {dateTime(last.created_at)}
                                </span>
                            )}
                        </div>
                        <div
                            role="table"
                            aria-label={`${sourceLabel[source] ?? source} kinds`}
                            className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 md:grid-cols-[minmax(0,16rem)_5.5rem_minmax(0,1fr)_auto] lg:grid-cols-[minmax(0,16rem)_5.5rem_4.5rem_5.5rem_minmax(0,1fr)_auto]"
                        >
                            <div
                                role="row"
                                className="col-span-full grid h-control grid-cols-subgrid items-center border-b-2 border-line"
                            >
                                <span role="columnheader" className="type-label">
                                    Kind
                                </span>
                                <span role="columnheader" className="text-right type-label">
                                    Records
                                </span>
                                <span role="columnheader" className="text-right type-label max-lg:hidden">
                                    Deleted
                                </span>
                                <span role="columnheader" className="text-right type-label max-lg:hidden">
                                    Revisions
                                </span>
                                <span role="columnheader" className="type-label max-md:hidden">
                                    {span ? `${monthLabel(span[0])} – ${monthLabel(span[1])}` : 'Months'}
                                </span>
                                <span role="columnheader" className="type-label max-md:hidden">
                                    First – latest
                                </span>
                            </div>
                            {of.map((s) => (
                                <div
                                    key={s.kind}
                                    role="row"
                                    className="col-span-full grid min-h-row grid-cols-subgrid items-center border-b border-line py-1"
                                >
                                    <span role="cell" className="min-w-0">
                                        <Link
                                            href={recordsHref(s.source, s.kind)}
                                            className={`block truncate font-mono text-meta underline-offset-2 hover:underline ${focusRing}`}
                                            title={`${s.kind}: stored rows`}
                                        >
                                            {s.kind}
                                        </Link>
                                        <span className="block text-xs text-mute md:hidden">
                                            {dayOf(s.first_recorded_at)} – {dayOf(s.latest_recorded_at)}
                                        </span>
                                    </span>
                                    <span role="cell" className="text-right">
                                        {s.records.toLocaleString()}
                                    </span>
                                    <span role="cell" className="text-right text-mute max-lg:hidden">
                                        {s.deleted.toLocaleString()}
                                    </span>
                                    <span role="cell" className="text-right text-mute max-lg:hidden">
                                        {s.revisions.toLocaleString()}
                                    </span>
                                    <span role="cell" className="min-w-0 max-md:hidden">
                                        {span && s.months.length > 0 && (
                                            <Strip
                                                months={new Map(s.months)}
                                                from={span[0]}
                                                to={span[1]}
                                                marked={monthOf(selected)}
                                                onPick={onPick}
                                                label={`${s.kind}: rows recorded by month`}
                                                className="h-3 text-fg"
                                            />
                                        )}
                                    </span>
                                    <span role="cell" className="text-meta whitespace-nowrap text-mute max-md:hidden">
                                        {dayOf(s.first_recorded_at)} – {dayOf(s.latest_recorded_at)}
                                    </span>
                                </div>
                            ))}
                        </div>
                        {stock && of.length === 0 && (
                            <p className="flex h-control items-center text-mute">
                                {all.length ? `Nothing matches “${q.trim()}”.` : 'No records.'}
                            </p>
                        )}
                    </div>
                );
            })}
        </section>
    );
}
