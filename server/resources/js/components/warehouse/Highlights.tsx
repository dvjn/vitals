import { Label, Num } from '@/components/activity/parts';
import { card } from '@/components/ui/styles';
import { clockIn, longDate, shortDate } from './time';
import { type Highlight, type Highlights as Held, metricText, type Sleep } from './types';

/** Fills for the stages sources give sleep, by the words in their names. */
const stageFill: [RegExp, string][] = [
    [/awake|wake|out.of.bed|restless/i, 'bg-stage-awake'],
    [/rem/i, 'bg-stage-rem'],
    [/deep/i, 'bg-stage-deep'],
    [/light|asleep|sleep/i, 'bg-stage-light'],
];
const stageOrder = ['bg-stage-awake', 'bg-stage-rem', 'bg-stage-light', 'bg-stage-deep'];
const stageNames = ['Awake', 'REM', 'Light', 'Deep'];

/** A stage's row, top to bottom from awake to deep, or -1 for one no row stands for. */
const stageRow = (label: string) => stageOrder.indexOf(stageFill.find(([pattern]) => pattern.test(label))?.[1] ?? '');

/** Minutes as hours and minutes in display type: "6h 10m". */
function Hours({ minutes, className = '' }: { minutes: number; className?: string }) {
    const whole = Math.round(minutes);
    return (
        <span className={`inline-flex items-baseline gap-[0.2em] ${className}`}>
            {whole >= 60 && <Num value={String(Math.floor(whole / 60))} unit="h" />}
            <Num value={String(whole % 60)} unit="m" />
        </span>
    );
}

const hours = (minutes: number) => {
    const whole = Math.round(minutes);
    return whole >= 60 ? `${Math.floor(whole / 60)}h ${whole % 60}m` : `${whole}m`;
};

const figure = (v: number) => v.toLocaleString(undefined, { maximumFractionDigits: v >= 100 ? 0 : 1 });

/**
 * A highlight's days as bars, the latest one solid, each drawn between the
 * lowest and highest of them. A day without a value is a dash.
 */
function Spark({ of: h, show, className = '' }: { of: Highlight; show: (v: number) => string; className?: string }) {
    const stored = h.recent.filter((v): v is number => v != null);
    const lo = Math.min(...stored);
    const hi = Math.max(...stored);
    return (
        <div
            role="img"
            aria-label={`${h.label}: the ${h.recent.length} days to ${shortDate(h.date)}, from ${show(lo)} to ${show(hi)}, drawn between the two`}
            className={`flex items-end gap-0.5 ${metricText[h.metric]} ${className}`}
        >
            {h.recent.map((v, i) => (
                <span
                    key={i}
                    className={`min-w-0 flex-1 rounded-[1px] ${v == null ? 'h-px bg-line-strong' : `bg-current ${i === h.recent.length - 1 ? '' : 'opacity-35'}`}`}
                    style={v == null ? undefined : { height: `${hi > lo ? 20 + 80 * ((v - lo) / (hi - lo)) : 100}%` }}
                />
            ))}
        </div>
    );
}

function Head({ of: h }: { of: Highlight }) {
    return (
        <div className="flex min-w-0 flex-wrap items-center justify-between gap-x-2">
            <Label className="flex min-w-0 items-center gap-2 text-fg">
                <span className={`size-2 flex-none slant bg-current ${metricText[h.metric]}`} />
                <span className="truncate">{h.label}</span>
            </Label>
            <span className="flex-none text-meta text-mute">{shortDate(h.date)}</span>
        </div>
    );
}

/** One measurement's latest day: its value, the days up to it, and the average of the seven before it. */
function Metric({ of: h, className = '' }: { of: Highlight; className?: string }) {
    return (
        <section aria-label={h.label} className={`flex min-w-0 flex-col gap-3 ${card} ${className}`}>
            <Head of={h} />
            <Num value={figure(h.value)} unit={h.unit} className="text-5xl leading-[0.9]" />
            <Spark of={h} show={figure} className="mt-auto h-10" />
            <p className="truncate text-meta text-mute">
                {h.average == null ? (
                    'No earlier days'
                ) : (
                    <>
                        Prior 7 days avg <span className="font-semibold text-fg">{figure(h.average)}</span>
                    </>
                )}
                {h.origin && ` · ${h.origin}`}
            </p>
        </section>
    );
}

/** The latest night: how long its row says was slept, its stages over the night, and each stage's time. */
function Night({ sleep, timezone, className = '' }: { sleep: Sleep; timezone: string; className?: string }) {
    const clock = clockIn(timezone);
    const length = (new Date(sleep.end).getTime() - new Date(sleep.start).getTime()) / 1000;
    const stages = sleep.stages.map((s) => ({ ...s, row: stageRow(s.label) })).filter((s) => s.row >= 0);
    const totals = stageNames.map((_, row) =>
        stages.filter((s) => s.row === row).reduce((sum, s) => sum + (s.end - s.start) / 60, 0),
    );
    return (
        <section aria-label="Sleep" className={`flex min-w-0 flex-col gap-3 ${card} ${className}`}>
            <Head of={sleep} />
            <div className="flex min-w-0 flex-wrap items-end justify-between gap-x-4 gap-y-1">
                <Hours minutes={sleep.value} className="text-5xl leading-[0.9]" />
                <p className="text-meta text-mute">
                    {clock(new Date(sleep.start))} – {clock(new Date(sleep.end))}
                    {sleep.average != null && (
                        <>
                            {' '}
                            · prior 7 nights avg <span className="font-semibold text-fg">{hours(sleep.average)}</span>
                        </>
                    )}
                </p>
            </div>
            {stages.length > 0 && length > 0 ? (
                <>
                    <div
                        role="img"
                        aria-label={`Sleep stages on ${longDate(sleep.date)}: ${stageNames.map((name, i) => `${name} ${hours(totals[i])}`).join(', ')}`}
                        className="relative mt-auto h-14 overflow-hidden"
                    >
                        {stageNames.map((name, row) => (
                            <span
                                key={name}
                                className="absolute inset-x-0 border-t border-line"
                                style={{ top: `${row * 25}%` }}
                            />
                        ))}
                        {stages.map((s, i) => (
                            <span
                                key={i}
                                className={`absolute rounded-[1px] ${stageOrder[s.row]}`}
                                style={{
                                    left: `${(s.start / length) * 100}%`,
                                    width: `${((s.end - s.start) / length) * 100}%`,
                                    top: `${s.row * 25}%`,
                                    height: '25%',
                                }}
                            />
                        ))}
                    </div>
                    <dl className="grid grid-cols-4 gap-x-3">
                        {stageNames.map((name, row) => (
                            <div key={name} className="min-w-0">
                                <dt className="flex items-center gap-1.5 type-label text-[0.6875rem]">
                                    <span className={`size-2 flex-none slant ${stageOrder[row]}`} />
                                    <span className="truncate">{name}</span>
                                </dt>
                                <dd>
                                    <span className="type-display text-xl whitespace-nowrap">{hours(totals[row])}</span>
                                </dd>
                            </div>
                        ))}
                    </dl>
                </>
            ) : (
                <Spark of={sleep} show={hours} className="mt-auto h-10" />
            )}
        </section>
    );
}

/** Home's glance: the latest night, and the latest day of each measurement. */
export function Highlights({ held, timezone }: { held: Held; timezone: string }) {
    if (!held.sleep && held.metrics.length === 0) return null;
    return (
        <div
            className={`grid min-w-0 grid-cols-2 gap-2 sm:grid-cols-3 ${held.sleep ? 'lg:grid-cols-5' : ''}`}
            aria-label="Highlights"
        >
            {held.sleep && (
                <Night sleep={held.sleep} timezone={timezone} className="col-span-2 sm:col-span-3 lg:col-span-2" />
            )}
            {held.metrics.map((h, i) => (
                <Metric
                    key={`${h.source}/${h.kind}`}
                    of={h}
                    className={held.metrics.length % 2 && i === 0 ? 'max-sm:col-span-2' : ''}
                />
            ))}
        </div>
    );
}
