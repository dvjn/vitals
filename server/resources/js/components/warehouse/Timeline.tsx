import { Link } from '@inertiajs/react';
import {
    createContext,
    type KeyboardEvent,
    memo,
    type PointerEvent,
    type ReactNode,
    useContext,
    useMemo,
    useRef,
    useState,
} from 'react';
import { card, focusRing } from '@/components/ui/styles';
import { amount, clockIn } from './time';
import { type Day, type Deltas, type Lane, metricText, recordsHref, type Series, type Span, type Spans } from './types';

/** Where the reader points on the timeline, in seconds from the day's start. */
const Cursor = createContext<number | null>(null);

const SLICE = 300;
const HOURS = 3600;

/** Fills for the stages sources give sleep, by the words in their names. */
export const stageFill: [RegExp, string][] = [
    [/awake|wake|out.of.bed|restless/i, 'bg-stage-awake'],
    [/rem/i, 'bg-stage-rem'],
    [/deep/i, 'bg-stage-deep'],
    [/light|asleep|sleep/i, 'bg-stage-light'],
];
export const stageOrder = ['bg-stage-awake', 'bg-stage-rem', 'bg-stage-light', 'bg-stage-deep'];

const activityFill: [RegExp, string][] = [
    [/run|jog/i, 'bg-run'],
    [/walk|hik|foot/i, 'bg-walk'],
    [/bik|cycl|rid/i, 'bg-ride'],
];

const metricFill: Record<Lane['metric'], string> = {
    hr: 'bg-hr',
    hrv: 'bg-hrv',
    sleep: 'bg-sleep',
    steps: 'bg-steps',
    run: 'bg-run',
    walk: 'bg-walk',
    ride: 'bg-ride',
    other: 'bg-other',
};

/** The order lanes are drawn in: the night, the body, what was done, how far. */
const laneOrder = [
    'health.user_sleeps',
    'health.user_sleep_stages',
    'fit.sleep.segment',
    'health.heart_rate',
    'fit.heart_rate.bpm',
    'health.heart_rate_variability',
    'health.oxygen_saturation',
    'health.body_temperature',
    'activity_file',
    'health.user_exercises',
    'fit.session',
    'fit.activity.segment',
    'fit.speed',
    'health.steps',
    'fit.step_count.delta',
    'health.distance',
    'fit.distance.delta',
    'health.active_zone_minutes',
    'health.sedentary_period',
];

const count = (n: number, one: string) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`;

/** Google Fit's names for the activity codes its segments store. */
const fitActivity: Record<string, string> = {
    '0': 'in vehicle',
    '1': 'biking',
    '2': 'on foot',
    '3': 'still',
    '4': 'unknown',
    '5': 'tilting',
    '7': 'walking',
    '8': 'running',
    '9': 'aerobics',
    '35': 'hiking',
    '56': 'jogging',
    '58': 'treadmill running',
    '72': 'sleeping',
    '80': 'strength training',
    '82': 'swimming',
    '93': 'fitness walking',
    '95': 'treadmill walking',
    '100': 'yoga',
    '108': 'other',
    '109': 'light sleep',
    '110': 'deep sleep',
    '111': 'REM sleep',
    '112': 'awake',
};
const fitSleep: Record<string, string> = {
    '1': 'awake',
    '2': 'sleep',
    '3': 'out of bed',
    '4': 'light sleep',
    '5': 'deep sleep',
    '6': 'REM sleep',
};

/** A span's label as the reader sees it: a code's name with the code, else the stored text. */
function spanLabel(kind: string, label: string): string {
    const names = kind === 'fit.activity.segment' ? fitActivity : kind === 'fit.sleep.segment' ? fitSleep : null;
    if (!names) return label.toLowerCase().replaceAll('_', ' ');
    return names[label] ? `${names[label]} (${label})` : `code ${label}`;
}

function spanFill(lane: Lane, shown: string): string {
    const sets = lane.metric === 'sleep' ? [stageFill] : [activityFill, stageFill];
    for (const set of sets) {
        const hit = set.find(([pattern]) => pattern.test(shown));
        if (hit) return hit[1];
    }
    return metricFill[lane.metric];
}

/**
 * A day's stored records on one time axis: sampled kinds as the range of each
 * five minutes' samples, amounts as one bar a stored row, and intervals as
 * bands. Pointing at a time, or moving along the axis with the arrow keys,
 * reads out what each lane holds there.
 */
export function Timeline({ day, timezone }: { day: Day; timezone: string }) {
    const [cursor, setCursor] = useState<number | null>(null);
    const axis = useRef<HTMLDivElement>(null);
    const from = useMemo(() => new Date(day.from).getTime(), [day.from]);
    const seconds = (new Date(day.to).getTime() - from) / 1000;
    const clock = useMemo(() => {
        const format = clockIn(timezone);
        return (s: number) => format(new Date(from + s * 1000));
    }, [timezone, from]);

    const ordered = useMemo(() => {
        const key = (l: Lane) => `${l.source}/${l.kind}`;
        const rank = (l: Lane) => (laneOrder.includes(l.kind) ? laneOrder.indexOf(l.kind) : laneOrder.length);
        return [
            ...day.spans.map((lane) => ({ as: 'spans' as const, lane, key: key(lane) })),
            ...day.series.map((lane) => ({ as: 'series' as const, lane, key: key(lane) })),
            ...day.deltas.map((lane) => ({ as: 'deltas' as const, lane, key: key(lane) })),
        ].sort((a, b) => rank(a.lane) - rank(b.lane));
    }, [day]);
    const lanes = ordered.length;
    const ticks = Array.from({ length: Math.floor(seconds / (3 * HOURS)) + 1 }, (_, i) => i * 3 * HOURS);

    const point = (e: PointerEvent) => {
        const box = axis.current?.getBoundingClientRect();
        if (!box || box.width === 0) return;
        const at = (e.clientX - box.left) / box.width;
        setCursor(at < 0 || at > 1 ? null : Math.min(seconds - 1, at * seconds));
    };
    const step = (e: KeyboardEvent) => {
        const by = e.shiftKey ? HOURS : SLICE;
        const at = cursor ?? seconds / 2;
        const moves: Record<string, number | null> = {
            ArrowLeft: Math.max(0, at - by),
            ArrowRight: Math.min(seconds - SLICE, at + by),
            Home: 0,
            End: seconds - SLICE,
            Escape: null,
        };
        if (!(e.key in moves)) return;
        e.preventDefault();
        e.stopPropagation();
        const to = moves[e.key];
        setCursor(to == null ? null : Math.floor(to / SLICE) * SLICE);
    };

    return (
        <section className={`flex min-w-0 flex-col gap-4 ${card}`} aria-label="Timeline">
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h2 className="type-display text-2xl">Timeline</h2>
                <span className="text-meta text-mute">
                    {lanes === 0 ? 'Nothing the timeline draws' : `Times in ${timezone.replaceAll('_', ' ')}`}
                </span>
            </div>
            {lanes === 0 ? (
                <p className="text-mute">
                    No heart rate, sleep, steps, distance or activity rows recorded this day. Every kind recorded is
                    listed below.
                </p>
            ) : (
                <Cursor value={cursor}>
                    <div
                        className="flex touch-pan-y flex-col gap-5"
                        onPointerMove={point}
                        onPointerDown={point}
                        onPointerLeave={() => setCursor(null)}
                    >
                        <Row label={<span className="type-label max-md:hidden">Time</span>} tight>
                            <div
                                ref={axis}
                                tabIndex={0}
                                role="slider"
                                aria-label="Time on the timeline"
                                aria-valuemin={0}
                                aria-valuemax={Math.round(seconds / 60)}
                                aria-valuenow={cursor == null ? undefined : Math.round(cursor / 60)}
                                aria-valuetext={cursor == null ? 'No time picked' : clock(cursor)}
                                onKeyDown={step}
                                onBlur={() => setCursor(null)}
                                className={`relative h-6 min-w-0 flex-1 rounded-control ${focusRing}`}
                            >
                                {ticks.map((t, i) => (
                                    <span
                                        key={t}
                                        className={`absolute top-1 type-label text-[0.6875rem] ${i % 2 ? 'max-sm:hidden' : ''} ${t === 0 ? '' : t >= seconds ? '-translate-x-full' : '-translate-x-1/2'}`}
                                        style={{ left: `${(t / seconds) * 100}%` }}
                                    >
                                        {String(t / HOURS).padStart(2, '0')}
                                    </span>
                                ))}
                                {cursor != null && (
                                    <span
                                        className="absolute top-0.5 z-10 -translate-x-1/2 rounded-sm bg-fg px-1.5 font-display text-sm font-bold text-card"
                                        style={{ left: `${Math.min(96, Math.max(4, (cursor / seconds) * 100))}%` }}
                                    >
                                        {clock(cursor)}
                                    </span>
                                )}
                            </div>
                            <Gutter />
                        </Row>
                        {ordered.map((l) =>
                            l.as === 'spans' ? (
                                <SpanLane key={l.key} lane={l.lane} day={day.date} seconds={seconds} clock={clock} />
                            ) : l.as === 'series' ? (
                                <SeriesLane key={l.key} lane={l.lane} day={day.date} seconds={seconds} />
                            ) : (
                                <DeltaLane key={l.key} lane={l.lane} day={day.date} seconds={seconds} />
                            ),
                        )}
                    </div>
                    <p className="text-meta text-mute">
                        {[
                            day.series.length > 0 &&
                                'A line’s marks each span the lowest and highest of the samples stored in five minutes.',
                            day.deltas.length > 0 &&
                                'A bar is one stored amount over the time it covers, its height on a square-root scale.',
                            day.spans.length > 0 && 'A band is one stored interval.',
                        ]
                            .filter(Boolean)
                            .join(' ')}
                    </p>
                </Cursor>
            )}
        </section>
    );
}

/** A lane: its label beside its plot, or above it on a phone. */
function Row({ label, tight = false, children }: { label: ReactNode; tight?: boolean; children: ReactNode }) {
    return (
        <div
            className={`grid min-w-0 grid-cols-1 gap-x-4 md:grid-cols-[11rem_minmax(0,1fr)] ${tight ? '' : 'gap-y-1.5'}`}
        >
            <div className="min-w-0">{label}</div>
            <div className="flex min-w-0 gap-2">{children}</div>
        </div>
    );
}

/** The column right of the plots, for a scale's ends or a band's name. */
function Gutter({ children }: { children?: ReactNode }) {
    return (
        <div className="flex w-14 flex-none flex-col justify-between text-right text-[0.6875rem] leading-tight text-mute">
            {children}
        </div>
    );
}

function LaneLabel({
    lane,
    day,
    stored,
    reading,
}: {
    lane: Lane;
    day: string;
    stored: string;
    reading: string | null;
}) {
    return (
        <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 md:flex-col md:gap-y-0.5">
            <span className="flex items-center gap-2 type-label text-fg">
                <span className={`size-2 flex-none slant ${metricFill[lane.metric]}`} />
                {lane.label}
            </span>
            <Link
                href={recordsHref(lane.source, lane.kind, day)}
                className={`min-w-0 truncate font-mono text-xs text-mute underline-offset-2 hover:text-fg hover:underline md:max-w-full ${focusRing}`}
                title={lane.kind}
            >
                {lane.kind}
            </Link>
            <span className={`text-meta max-md:ml-auto ${reading ? 'font-semibold text-fg' : 'text-mute'}`}>
                {reading ?? stored}
            </span>
        </div>
    );
}

/** The plot's frame: hour lines behind, the reader's cursor in front. */
function Plot({ seconds, className, children }: { seconds: number; className: string; children: ReactNode }) {
    const lines = Array.from({ length: Math.floor(seconds / (3 * HOURS)) + 1 }, (_, i) => i * 3 * HOURS);
    return (
        <div className={`relative min-w-0 flex-1 ${className}`}>
            {lines.map((t) => (
                <span
                    key={t}
                    className="absolute inset-y-0 w-px bg-line"
                    style={{ left: `min(${(t / seconds) * 100}%, calc(100% - 1px))` }}
                />
            ))}
            {children}
            <CursorLine seconds={seconds} />
        </div>
    );
}

function CursorLine({ seconds }: { seconds: number }) {
    const cursor = useContext(Cursor);
    if (cursor == null) return null;
    return (
        <span
            className="pointer-events-none absolute inset-y-0 w-0.5 -translate-x-1/2 bg-fg"
            style={{ left: `${(cursor / seconds) * 100}%` }}
        />
    );
}

const withUnit = (text: string, unit: string) => (unit ? `${text} ${unit}` : text);

function SeriesLane({ lane, day, seconds }: { lane: Series; day: string; seconds: number }) {
    const cursor = useContext(Cursor);
    const at = cursor == null ? undefined : lane.points.find(([slice]) => slice === Math.floor(cursor / SLICE));
    const reading =
        cursor == null
            ? null
            : at
              ? withUnit(at[1] === at[2] ? amount(at[1]) : `${amount(at[1])}–${amount(at[2])}`, lane.unit)
              : 'No samples';
    const lo = Math.min(...lane.points.map((p) => p[1]));
    const hi = Math.max(...lane.points.map((p) => p[2]));
    return (
        <Row label={<LaneLabel lane={lane} day={day} stored={count(lane.samples, 'sample')} reading={reading} />}>
            <div className="flex min-w-0 flex-1 flex-col gap-1">
                <div className="flex min-w-0 gap-2">
                    <Plot seconds={seconds} className={`h-24 ${metricText[lane.metric]}`}>
                        <SeriesMarks points={lane.points} slices={seconds / SLICE} lo={lo} hi={hi} label={lane.label} />
                    </Plot>
                    <Gutter>
                        <span>{withUnit(amount(hi), lane.unit)}</span>
                        <span>{withUnit(amount(lo), lane.unit)}</span>
                    </Gutter>
                </div>
            </div>
        </Row>
    );
}

const SeriesMarks = memo(function SeriesMarks({
    points,
    slices,
    lo,
    hi,
    label,
}: {
    points: Series['points'];
    slices: number;
    lo: number;
    hi: number;
    label: string;
}) {
    const span = hi - lo || 1;
    const y = (v: number) => (6 + (1 - (v - lo) / span) * 88).toFixed(1);
    const d = points.map(([slice, a, b]) => `M${slice + 0.5} ${y(b)}V${y(a)}`).join('');
    return (
        <svg
            viewBox={`0 0 ${slices} 100`}
            preserveAspectRatio="none"
            className="absolute inset-0 size-full"
            role="img"
            aria-label={`${label}: ${points.length} marks between ${amount(lo)} and ${amount(hi)}`}
        >
            <path
                d={d}
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                vectorEffect="non-scaling-stroke"
            />
        </svg>
    );
});

function DeltaLane({ lane, day, seconds }: { lane: Deltas; day: string; seconds: number }) {
    const cursor = useContext(Cursor);
    const wide = seconds / 240;
    const at =
        cursor == null
            ? []
            : lane.bars.filter(
                  ([start, end]) => cursor >= start - wide / 2 && cursor <= Math.max(end, start + wide / 2),
              );
    const reading =
        cursor == null
            ? null
            : at.length
              ? withUnit(
                    at
                        .slice(0, 3)
                        .map((b) => amount(b[2]))
                        .join(', ') + (at.length > 3 ? '…' : ''),
                    lane.unit,
                )
              : 'No rows';
    const top = Math.max(...lane.bars.map((b) => b[2]));
    return (
        <Row
            label={
                <LaneLabel
                    lane={lane}
                    day={day}
                    stored={`${lane.truncated ? 'First ' : ''}${count(lane.bars.length, 'row')}`}
                    reading={reading}
                />
            }
        >
            <div className="flex min-w-0 flex-1 flex-col gap-1">
                <div className="flex min-w-0 gap-2">
                    <Plot seconds={seconds} className={`h-16 ${metricText[lane.metric]}`}>
                        <DeltaMarks bars={lane.bars} seconds={seconds} top={top} label={lane.label} />
                    </Plot>
                    <Gutter>
                        <span>{withUnit(amount(top), lane.unit)}</span>
                        <span>0</span>
                    </Gutter>
                </div>
            </div>
        </Row>
    );
}

const DeltaMarks = memo(function DeltaMarks({
    bars,
    seconds,
    top,
    label,
}: {
    bars: Deltas['bars'];
    seconds: number;
    top: number;
    label: string;
}) {
    const narrow = seconds / 600;
    return (
        <svg
            viewBox={`0 0 ${seconds} 100`}
            preserveAspectRatio="none"
            className="absolute inset-0 size-full"
            role="img"
            aria-label={`${label}: ${bars.length} stored amounts, the largest ${amount(top)}`}
        >
            {bars.map(([start, end, value], i) => {
                const height = top > 0 ? Math.max(2, Math.sqrt(Math.max(0, value) / top) * 96) : 2;
                return (
                    <rect
                        key={i}
                        x={start}
                        y={100 - height}
                        width={Math.max(end - start, narrow)}
                        height={height}
                        fill="currentColor"
                        opacity={end - start > narrow * 4 ? 0.55 : 1}
                    />
                );
            })}
        </svg>
    );
});

function SpanLane({
    lane,
    day,
    seconds,
    clock,
}: {
    lane: Spans;
    day: string;
    seconds: number;
    clock: (s: number) => string;
}) {
    const cursor = useContext(Cursor);
    const at = cursor == null ? [] : lane.spans.filter((s) => cursor >= s.start && cursor <= s.end);
    const reading =
        cursor == null
            ? null
            : at.length
              ? [...new Set(at.map((s) => spanLabel(lane.kind, s.label) || lane.label.toLowerCase()))].join(', ')
              : '–';
    return (
        <Row
            label={
                <LaneLabel
                    lane={lane}
                    day={day}
                    stored={`${lane.truncated ? 'First ' : ''}${count(lane.spans.length, 'row')}`}
                    reading={reading}
                />
            }
        >
            <SpanBands lane={lane} seconds={seconds} clock={clock} />
        </Row>
    );
}

const SpanBands = memo(function SpanBands({
    lane,
    seconds,
    clock,
}: {
    lane: Spans;
    seconds: number;
    clock: (s: number) => string;
}) {
    const bands = useMemo(() => {
        const by = new Map<string, { name: string; fill: string; spans: Span[] }>();
        for (const s of lane.spans) {
            const name = spanLabel(lane.kind, s.label);
            const band = by.get(name) ?? { name, fill: spanFill(lane, name), spans: [] };
            band.spans.push(s);
            by.set(name, band);
        }
        const all = [...by.values()];
        if (all.length > 6) return [{ name: '', fill: metricFill[lane.metric], spans: lane.spans }];
        const rank = (fill: string) => (stageOrder.includes(fill) ? stageOrder.indexOf(fill) : stageOrder.length);
        return all.sort((a, b) => rank(a.fill) - rank(b.fill));
    }, [lane]);
    return (
        <div className="flex min-w-0 flex-1 flex-col gap-0.5" role="img" aria-label={describe(lane, bands, clock)}>
            {bands.map((band) => (
                <div key={band.name} className="flex min-w-0 gap-2">
                    <Plot seconds={seconds} className={bands.length > 1 ? 'h-4' : 'h-6'}>
                        {band.spans.map((s, i) => {
                            const start = Math.max(0, s.start);
                            const end = Math.min(seconds, Math.max(s.end, s.start));
                            return (
                                <span
                                    key={i}
                                    title={`${band.name || lane.label} ${clock(s.start)}–${clock(s.end)}`}
                                    className={`absolute inset-y-0 min-w-0.5 rounded-[1px] ${band.fill}`}
                                    style={{
                                        left: `${(start / seconds) * 100}%`,
                                        width: `${((end - start) / seconds) * 100}%`,
                                    }}
                                />
                            );
                        })}
                    </Plot>
                    <Gutter>
                        <span className="truncate type-label text-[0.6875rem]" title={band.name}>
                            {band.name}
                        </span>
                    </Gutter>
                </div>
            ))}
        </div>
    );
});

function describe(lane: Spans, bands: { name: string; spans: Span[] }[], clock: (s: number) => string): string {
    const first = lane.spans[0];
    const last = lane.spans[lane.spans.length - 1];
    const names = bands
        .map((b) => b.name)
        .filter(Boolean)
        .join(', ');
    return `${lane.label}: ${lane.spans.length} stored intervals from ${clock(first.start)} to ${clock(last.end)}${names ? `: ${names}` : ''}`;
}
