import { Link } from '@inertiajs/react';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { RouteSketch } from '@/components/activity/charts';
import { type Activity, kindFill, km, sportName } from '@/components/activity/format';
import { facts, Label, Num, Series } from '@/components/activity/parts';
import { buttonRing, card, focusRing } from '@/components/ui/styles';
import { clockIn, longDate, shortDate } from './time';
import { type DailyRow, type Day, type DayKind, recordsHref, sourceLabel } from './types';

/** A step on the leading card: dark on volt. */
function Hop({
    label,
    keys,
    disabled,
    onClick,
    children,
}: {
    label: string;
    keys?: string;
    disabled?: boolean;
    onClick: () => void;
    children: ReactNode;
}) {
    return (
        <button
            type="button"
            aria-label={label}
            aria-keyshortcuts={keys}
            disabled={disabled}
            onClick={onClick}
            className={`inline-flex h-control cursor-pointer items-center justify-center gap-1 rounded-control bg-on-accent px-3 font-display text-base font-bold tracking-wider whitespace-nowrap text-accent uppercase italic hover:brightness-125 disabled:cursor-default disabled:opacity-30 ${buttonRing} focus-visible:outline-on-accent`}
        >
            {children}
        </button>
    );
}

/**
 * The day in view, leading the page: its date, how much the store holds of
 * it, and the steps to the days around it that hold records.
 */
export function DayHeader({
    day,
    timezone,
    latest,
    onPick,
    className = '',
}: {
    day: Day;
    timezone: string;
    latest: string;
    onPick: (date: string) => void;
    className?: string;
}) {
    const rows = day.kinds.reduce((n, k) => n + k.rows, 0);
    const sources = new Set(day.kinds.map((k) => k.source)).size;
    const counts: [string, string][] = [
        ['Rows', rows.toLocaleString()],
        ['Kinds', String(day.kinds.length)],
        ['Sources', String(sources)],
        ['Activities', String(day.activities.length)],
    ];
    return (
        <section
            aria-label="Day"
            className={`flex min-w-0 flex-col gap-4 cut-corner rounded-card bg-accent p-4 text-on-accent sm:p-5 ${className}`}
        >
            <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
                <Label className="text-on-accent/70">Day · {timezone.replaceAll('_', ' ')}</Label>
                <div className="flex flex-wrap items-center gap-1.5">
                    <Hop
                        label={day.earlier ? `Earlier: ${longDate(day.earlier)}` : 'No earlier records'}
                        keys="ArrowLeft"
                        disabled={!day.earlier}
                        onClick={() => day.earlier && onPick(day.earlier)}
                    >
                        <ChevronLeft size={16} />
                        <span className="max-sm:hidden">Earlier</span>
                    </Hop>
                    <input
                        type="date"
                        aria-label="Day"
                        value={day.date}
                        max="9999-12-31"
                        onChange={(e) => e.target.value && onPick(e.target.value)}
                        className={`h-control min-w-0 rounded-control bg-on-accent/10 px-2 font-display text-base font-bold tracking-wide text-on-accent [color-scheme:light] ${buttonRing} focus-visible:outline-on-accent`}
                    />
                    <Hop
                        label={day.later ? `Later: ${longDate(day.later)}` : 'No later records'}
                        keys="ArrowRight"
                        disabled={!day.later}
                        onClick={() => day.later && onPick(day.later)}
                    >
                        <span className="max-sm:hidden">Later</span>
                        <ChevronRight size={16} />
                    </Hop>
                    <Hop
                        label="Latest day with records"
                        keys="l"
                        disabled={day.date === latest}
                        onClick={() => onPick(latest)}
                    >
                        Latest
                    </Hop>
                </div>
            </div>
            <h2 className="type-display text-6xl leading-[0.9] sm:text-7xl lg:text-8xl">{longDate(day.date)}</h2>
            <dl className="mt-auto grid grid-cols-2 gap-x-4 gap-y-2 border-t-2 border-on-accent pt-3 pr-6 sm:grid-cols-4">
                {counts.map(([label, value]) => (
                    <div key={label} className="min-w-0">
                        <dt className="truncate type-label text-on-accent/70">{label}</dt>
                        <dd>
                            <Num value={value} className="text-2xl sm:text-3xl" />
                        </dd>
                    </div>
                ))}
            </dl>
        </section>
    );
}

/** The activities that started in the day, each as its file recorded it. */
export function DayActivities({ activities, timezone }: { activities: Activity[]; timezone: string }) {
    const clock = clockIn(timezone);
    if (activities.length === 0) return null;
    return (
        <>
            {activities.map((a) => (
                <section
                    key={a.id}
                    className={`grid min-w-0 gap-x-6 gap-y-4 lg:grid-cols-3 ${card}`}
                    aria-label={a.name}
                >
                    <div className="flex min-w-0 flex-col gap-4 lg:col-span-2">
                        <div className="flex min-w-0 flex-1 gap-4">
                            <div className="flex min-w-0 flex-1 flex-col gap-4">
                                <div className="min-w-0">
                                    <Label className="flex items-center gap-2">
                                        <span className={`size-2 flex-none slant ${kindFill[a.kind]}`} />
                                        <span className="truncate">
                                            Activity · {sportName(a)} · {clock(new Date(a.start_time))}
                                        </span>
                                    </Label>
                                    <h3 className="mt-1 truncate type-display text-3xl">{a.name}</h3>
                                </div>
                                <Num
                                    value={km(a.distance_m)}
                                    unit="km"
                                    className="mt-auto text-6xl leading-[0.9] sm:text-7xl"
                                />
                            </div>
                            <RouteSketch
                                route={a.route}
                                className="size-24 flex-none self-center rounded-control bg-soft text-fg sm:size-44"
                                behind="var(--soft)"
                            />
                        </div>
                        <dl className="grid grid-cols-3 gap-x-4 gap-y-3 border-t-2 border-fg pt-3 sm:grid-cols-5">
                            {facts(a).map(([label, value, unit]) => (
                                <div key={label} className="min-w-0">
                                    <dt className="type-label">{label}</dt>
                                    <dd>
                                        <Num value={value} unit={unit} className="text-2xl" />
                                    </dd>
                                </div>
                            ))}
                        </dl>
                    </div>
                    <div className="flex min-w-0 flex-col gap-5">
                        <Series activity={a} />
                    </div>
                </section>
            ))}
        </>
    );
}

const dailyLabel: Record<string, string> = {
    'health.daily_resting_heart_rate': 'Resting heart rate',
    'health.daily_heart_rate_variability': 'Heart rate variability',
    'health.daily_readiness': 'Readiness',
    'health.daily_oxygen_saturation': 'Oxygen saturation',
    'health.daily_respiratory_rate': 'Respiratory rate',
    'health.daily_sleep_temperature_derivations': 'Sleep temperature',
    'health.daily_heart_rate_zones': 'Heart rate zones',
    'health.cardio_load_observed_interval': 'Cardio load interval',
    'health.cardio_acute_chronic_workload_ratio': 'Workload ratio',
    'fit.daily_activity_metrics': 'Daily activity metrics',
};

/** The fields of a stored row that hold something, as text. */
function fields(payload: unknown): [string, string][] {
    if (payload == null || typeof payload !== 'object' || Array.isArray(payload)) {
        return [['value', JSON.stringify(payload)]];
    }
    return Object.entries(payload)
        .map(([name, value]): [string, string] => [name, typeof value === 'string' ? value : JSON.stringify(value)])
        .filter(([, value]) => value !== '' && value !== 'null');
}

/** The rows sources keep one of a day, every field as stored. */
export function DailyRows({ rows, day }: { rows: DailyRow[]; day: string }) {
    if (rows.length === 0) return null;
    return (
        <section className={`flex min-w-0 flex-col gap-4 ${card}`} aria-label="Daily rows">
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h2 className="type-display text-2xl">Daily rows</h2>
                <span className="text-meta text-mute">Rows dated {shortDate(day)}, every field as stored</span>
            </div>
            <div className="grid min-w-0 gap-x-6 gap-y-4 md:grid-cols-2">
                {rows.map((row, i) => (
                    <div key={i} className="flex min-w-0 flex-col gap-2 border-t-2 border-line pt-2">
                        <div className="flex min-w-0 flex-wrap items-baseline justify-between gap-x-3">
                            <span className="type-label text-fg">{dailyLabel[row.kind] ?? row.kind}</span>
                            <Link
                                href={recordsHref(row.source, row.kind, day)}
                                className={`truncate font-mono text-xs text-mute underline-offset-2 hover:text-fg hover:underline ${focusRing}`}
                            >
                                {row.kind}
                            </Link>
                        </div>
                        <dl className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-0.5">
                            {fields(row.payload).map(([name, value]) => (
                                <div key={name} className="col-span-full grid min-w-0 grid-cols-subgrid">
                                    <dt className="min-w-0 break-words text-mute">{name}</dt>
                                    <dd className="max-w-48 min-w-0 text-right font-semibold break-words sm:max-w-64">
                                        {value.length > 80 ? `${value.slice(0, 80)}…` : value}
                                    </dd>
                                </div>
                            ))}
                        </dl>
                    </div>
                ))}
            </div>
        </section>
    );
}

/** A day's quarter hours as cells, darker the more rows a quarter hour holds. */
function Slots({ slots, label }: { slots: number[]; label: string }) {
    const most = Math.max(1, ...slots);
    return (
        <svg
            viewBox={`0 0 ${slots.length} 10`}
            preserveAspectRatio="none"
            role="img"
            aria-label={label}
            className="h-3 w-full min-w-0 text-fg"
        >
            <rect width={slots.length} height="10" fill="var(--soft)" />
            {slots.map((rows, i) =>
                rows ? (
                    <rect
                        key={i}
                        x={i}
                        width="1.02"
                        height="10"
                        fill="currentColor"
                        opacity={0.35 + 0.65 * (Math.log(rows + 1) / Math.log(most + 1))}
                    />
                ) : null,
            )}
        </svg>
    );
}

/** Every kind with rows recorded in the day, each opening its stored rows. */
export function DayKinds({ kinds, day }: { kinds: DayKind[]; day: string }) {
    const sources = [...new Set(kinds.map((k) => k.source))];
    return (
        <section className={`flex min-w-0 flex-col gap-3 ${card}`} aria-label="Recorded this day">
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h2 className="type-display text-2xl">Recorded this day</h2>
                <span className="text-meta text-mute">Every stored row, by kind and quarter hour</span>
            </div>
            {kinds.length === 0 && <p className="text-mute">No rows recorded on {longDate(day)}.</p>}
            {sources.map((source) => (
                <div key={source} className="flex min-w-0 flex-col">
                    <div className="grid h-row grid-cols-[minmax(0,1fr)_4.5rem] items-center gap-x-4 border-b-2 border-line md:grid-cols-[minmax(0,16rem)_4.5rem_minmax(0,1fr)]">
                        <span className="type-label text-fg">{sourceLabel[source] ?? source}</span>
                        <span className="text-right type-label">Rows</span>
                        <span className="flex justify-between type-label max-md:hidden">
                            <span>00</span>
                            <span>06</span>
                            <span>12</span>
                            <span>18</span>
                            <span>24</span>
                        </span>
                    </div>
                    <ul className="flex flex-col">
                        {kinds
                            .filter((k) => k.source === source)
                            .map((k) => (
                                <li key={k.kind} className="border-b border-line">
                                    <Link
                                        href={recordsHref(k.source, k.kind, day)}
                                        aria-label={`${k.kind}: ${k.rows.toLocaleString()} rows`}
                                        className={`grid min-h-row grid-cols-[minmax(0,1fr)_4.5rem] items-center gap-x-4 gap-y-1 py-1.5 hover:bg-soft md:grid-cols-[minmax(0,16rem)_4.5rem_minmax(0,1fr)] ${focusRing}`}
                                    >
                                        <span className="truncate font-mono text-meta">{k.kind}</span>
                                        <span className="text-right">{k.rows.toLocaleString()}</span>
                                        <span className="max-md:col-span-2">
                                            <Slots slots={k.slots} label={`${k.kind}: rows by quarter hour`} />
                                        </span>
                                    </Link>
                                </li>
                            ))}
                    </ul>
                </div>
            ))}
        </section>
    );
}
