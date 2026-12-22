import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { ReactNode } from 'react';
import { card, focusRing } from '@/components/ui/styles';
import { addDays, amount, fullDate, monthName, shortDate, weekday, weekend } from './time';
import { type Metric, metricText, type Month } from './types';

/** The kinds a month's rows of days-with-records stand for. */
const groups: { label: string; metric: Metric; kinds: RegExp }[] = [
    { label: 'Heart rate', metric: 'hr', kinds: /^(health\.heart_rate|fit\.heart_rate\.bpm)$/ },
    { label: 'Sleep', metric: 'sleep', kinds: /^(health\.user_sleep|fit\.sleep\.)/ },
    { label: 'Steps', metric: 'steps', kinds: /^(health\.steps|fit\.step_count\.delta)$/ },
    {
        label: 'Activities',
        metric: 'run',
        kinds: /^(activity_file|activity|fit\.session|health\.user_exercises)$/,
    },
];

const kindCount = (n: number) => (n === 0 ? '–' : `${n} ${n === 1 ? 'kind' : 'kinds'}`);

/**
 * A calendar month as a ledger, a column a day: which days hold records, and
 * the values of the rows sources keep one of a day, each bar one stored value.
 * A day's column opens that day.
 */
export function MonthLedger({
    month,
    selected,
    onPick,
}: {
    month: Month;
    selected: string;
    onPick: (date: string) => void;
}) {
    const days = month.days;
    const at = days.indexOf(selected);
    const kindsOn = days.map(() => 0);
    for (const p of month.presence) for (const d of p.days) kindsOn[d]++;
    const most = Math.max(1, ...kindsOn);
    const template = { gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))` };

    return (
        <section className={`flex min-w-0 flex-col gap-3 ${card}`} aria-label={monthName(month.month)}>
            <div className="flex items-center justify-between gap-3">
                <h2 className="type-display text-2xl">{monthName(month.month)}</h2>
                <div className="flex gap-1">
                    <Step label="Previous month" onClick={() => onPick(addDays(days[0], -1))}>
                        <ChevronLeft size={16} />
                    </Step>
                    <Step label="Next month" onClick={() => onPick(addDays(days[days.length - 1], 1))}>
                        <ChevronRight size={16} />
                    </Step>
                </div>
            </div>

            <div className="flex min-w-0 flex-col gap-2">
                <Line label={<span className="type-label max-md:hidden">Day</span>}>
                    <div className="grid" style={template}>
                        {days.map((d, i) => (
                            <button
                                key={d}
                                type="button"
                                onClick={() => onPick(d)}
                                aria-label={`${fullDate(d)}: ${kindsOn[i] ? `${kindsOn[i]} kinds with records` : 'no records'}`}
                                aria-current={i === at ? 'date' : undefined}
                                className={`flex h-10 min-w-0 cursor-pointer flex-col items-center justify-center rounded-sm font-display leading-none ${focusRing} ${i === at ? 'bg-accent text-on-accent' : `hover:bg-soft ${kindsOn[i] ? 'text-fg' : 'text-mute/60'}`}`}
                            >
                                <span
                                    className={`text-[0.5625rem] font-bold sm:text-[0.625rem] ${i === at ? '' : weekend(d) ? 'text-fg' : 'text-mute'}`}
                                >
                                    {weekday(d)}
                                </span>
                                <span className="text-[0.6875rem] font-extrabold tracking-tighter sm:text-base sm:tracking-normal sm:italic">
                                    {i + 1}
                                </span>
                            </button>
                        ))}
                    </div>
                </Line>

                <Line label="All kinds" value={at >= 0 ? kindCount(kindsOn[at]) : ''}>
                    <Cells template={template} days={days.length} selected={at}>
                        {days.map((d, i) => (
                            <span
                                key={d}
                                title={`${shortDate(d)}: ${kindsOn[i]} kinds`}
                                className={`h-3 rounded-[1px] ${kindsOn[i] ? 'bg-fg' : 'bg-soft'}`}
                                style={kindsOn[i] ? { opacity: 0.25 + 0.75 * (kindsOn[i] / most) } : undefined}
                            />
                        ))}
                    </Cells>
                </Line>
                {groups.map((g) => {
                    const of = month.presence.filter((p) => g.kinds.test(p.kind));
                    const on = new Set(of.flatMap((p) => p.days));
                    if (on.size === 0) return null;
                    const picked = of.filter((p) => p.days.includes(at)).length;
                    return (
                        <Line key={g.label} label={g.label} value={at >= 0 ? kindCount(picked) : ''}>
                            <Cells template={template} days={days.length} selected={at}>
                                {days.map((d, i) => (
                                    <span
                                        key={d}
                                        title={`${shortDate(d)}: ${on.has(i) ? 'rows' : 'none'}`}
                                        className={`h-3 rounded-[1px] ${on.has(i) ? `bg-current ${metricText[g.metric]}` : 'bg-soft'}`}
                                    />
                                ))}
                            </Cells>
                        </Line>
                    );
                })}

                {month.dailies.length > 0 && <div className="border-t border-line" />}
                {month.dailies.map((d) => {
                    const stored = d.values.filter((v): v is number => v != null);
                    const lo = Math.min(...stored);
                    const hi = Math.max(...stored);
                    const picked = at >= 0 ? d.values[at] : null;
                    return (
                        <Line
                            key={`${d.source}/${d.kind}`}
                            label={d.label}
                            hint={d.kind}
                            value={picked == null ? '–' : `${amount(picked)}${d.unit ? ` ${d.unit}` : ''}`}
                        >
                            <Cells
                                template={template}
                                days={days.length}
                                selected={at}
                                className={`h-8 items-end ${metricText[d.metric]}`}
                            >
                                {d.values.map((v, i) => (
                                    <span
                                        key={days[i]}
                                        title={
                                            v == null
                                                ? `${shortDate(days[i])}: no row`
                                                : `${shortDate(days[i])}: ${amount(v)} ${d.unit}`
                                        }
                                        className={v == null ? 'h-px bg-line' : 'rounded-[1px] bg-current'}
                                        style={
                                            v == null
                                                ? undefined
                                                : { height: `${hi > lo ? 25 + 75 * ((v - lo) / (hi - lo)) : 100}%` }
                                        }
                                    />
                                ))}
                            </Cells>
                        </Line>
                    );
                })}
            </div>
            <p className="text-meta text-mute">
                A filled cell is a day with rows recorded.
                {month.dailies.length > 0 &&
                    ' Each bar is one stored daily value, drawn between the month’s lowest and highest.'}
            </p>
        </section>
    );
}

function Step({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
    return (
        <button
            type="button"
            aria-label={label}
            onClick={onClick}
            className={`inline-flex size-8 cursor-pointer items-center justify-center rounded-control text-mute hover:bg-soft hover:text-fg ${focusRing}`}
        >
            {children}
        </button>
    );
}

/** A row of the ledger: its name left, the picked day's value right; on a phone both sit above it. */
function Line({
    label,
    hint,
    value,
    children,
}: {
    label: ReactNode;
    hint?: string;
    value?: string;
    children: ReactNode;
}) {
    return (
        <div className="grid min-w-0 grid-cols-2 items-center gap-x-4 gap-y-0.5 md:grid-cols-[11rem_minmax(0,1fr)_6rem]">
            <div className="min-w-0 truncate type-label" title={hint}>
                {label}
            </div>
            <div className="min-w-0 text-right font-display text-base font-bold md:order-last">{value}</div>
            <div className="col-span-2 min-w-0 md:col-span-1">{children}</div>
        </div>
    );
}

/** A day-a-column row of cells, with the picked day's column marked. */
function Cells({
    template,
    days,
    selected,
    className = '',
    children,
}: {
    template: { gridTemplateColumns: string };
    /** How many days the row has. */
    days: number;
    selected: number;
    className?: string;
    children: ReactNode;
}) {
    return (
        <div className="relative">
            {selected >= 0 && (
                <span
                    className="absolute -inset-y-1 rounded-sm bg-accent/25"
                    style={{ left: `${(selected / days) * 100}%`, width: `${100 / days}%` }}
                />
            )}
            <div className={`relative grid gap-x-px ${className}`} style={template}>
                {children}
            </div>
        </div>
    );
}
