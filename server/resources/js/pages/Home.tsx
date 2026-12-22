import { Link, router } from '@inertiajs/react';
import { ChevronDown } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { RouteSketch } from '@/components/activity/charts';
import { type Activity, dateTime, duration, kindFill, km, sportName } from '@/components/activity/format';
import { facts, Num, Series, Stat } from '@/components/activity/parts';
import { useKeys } from '@/components/keys';
import { buttonClass } from '@/components/ui/button';
import { card, focusRing } from '@/components/ui/styles';
import { DailyRows, DayActivities, DayHeader, DayKinds } from '@/components/warehouse/DayParts';
import { Coverage, Inventory, type LastImport } from '@/components/warehouse/Inventory';
import { MonthLedger } from '@/components/warehouse/MonthLedger';
import { Timeline } from '@/components/warehouse/Timeline';
import { type Day, dayHref, type Month, readerTimezone, type Stock } from '@/components/warehouse/types';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    /** Whether the warehouse holds nothing. */
    empty: boolean;
    /** The timezone the day and month are read in. */
    timezone: string;
    /** The date of the latest record. */
    latest: string;
    day: Day;
    month: Month;
    /** The latest activities, newest first, with their routes and series. */
    recent: Activity[];
    /** Each source's latest import. */
    imports: LastImport[];
    /** Every kind held, with its counts; it arrives after the page. */
    inventory?: Stock[];
}

const only = ['day', 'month', 'timezone', 'latest'];
const keys: [string, string][] = [
    ['←', 'earlier'],
    ['→', 'later'],
    ['L', 'latest'],
];

export default function Home({ empty, timezone, latest, day, month, recent, imports, inventory }: Props) {
    const [loading, setLoading] = useState(false);
    const pick = useCallback((date: string) => {
        router.get(
            dayHref(date),
            {},
            {
                only,
                preserveState: true,
                preserveScroll: true,
                onStart: () => setLoading(true),
                onFinish: () => setLoading(false),
            },
        );
    }, []);

    // Days are read in the reader's timezone, which a visit without one learns here.
    const asked = useRef(false);
    useEffect(() => {
        if (asked.current || readerTimezone() === timezone) return;
        asked.current = true;
        const stated = new URLSearchParams(window.location.search).get('day');
        router.get('/', stated ? { day: stated, tz: readerTimezone() } : { tz: readerTimezone() }, {
            only,
            preserveState: true,
            preserveScroll: true,
            replace: true,
        });
    }, [timezone]);

    useKeys(
        useMemo(
            () => ({
                ArrowLeft: () => day.earlier && pick(day.earlier),
                ArrowRight: () => day.later && pick(day.later),
                l: () => day.date !== latest && pick(latest),
            }),
            [day.earlier, day.later, day.date, latest, pick],
        ),
    );

    if (empty) {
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
        <AppShell title="Home" keys={keys}>
            <div className="flex min-w-0 flex-col gap-2 py-4">
                <div className="grid min-w-0 grid-cols-1 gap-2 lg:grid-cols-3">
                    <DayHeader day={day} timezone={timezone} latest={latest} onPick={pick} className="lg:col-span-2" />
                    <Coverage stock={inventory} selected={day.date} onPick={pick} />
                </div>
                <div
                    aria-busy={loading}
                    className={`flex min-w-0 flex-col gap-2 transition-opacity motion-reduce:transition-none ${loading ? 'opacity-60' : ''}`}
                >
                    <MonthLedger month={month} selected={day.date} onPick={pick} />
                    {day.kinds.length > 0 && <Timeline key={day.date} day={day} timezone={timezone} />}
                    <DayActivities activities={day.activities} timezone={timezone} />
                    <DailyRows rows={day.dailies} day={day.date} />
                    <DayKinds kinds={day.kinds} day={day.date} />
                </div>
                <Recent activities={recent} onPick={pick} />
                <Inventory stock={inventory} imports={imports} selected={day.date} onPick={pick} />
            </div>
        </AppShell>
    );
}

const dateOf = new Intl.DateTimeFormat('en-CA', { year: 'numeric', month: '2-digit', day: '2-digit' });

/** The latest activities; each opens to its route and series, and to its day. */
function Recent({ activities, onPick }: { activities: Activity[]; onPick: (date: string) => void }) {
    const [open, setOpen] = useState<string | null>(null);
    if (activities.length === 0) return null;
    return (
        <section className={`flex min-w-0 flex-col gap-2 ${card}`} aria-label="Recent activities">
            <h2 className="type-display text-2xl">Recent activities</h2>
            <ul className="flex flex-col">
                {activities.map((a) => {
                    const expanded = open === a.id;
                    return (
                        <li key={a.id} className="border-t border-line first:border-t-0">
                            <button
                                type="button"
                                aria-expanded={expanded}
                                onClick={() => setOpen(expanded ? null : a.id)}
                                className={`flex w-full min-w-0 cursor-pointer items-center gap-3 rounded-control py-2.5 text-left hover:bg-soft ${focusRing}`}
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
                                        <button
                                            type="button"
                                            onClick={() => {
                                                onPick(dateOf.format(new Date(a.start_time)));
                                                window.scrollTo({ top: 0 });
                                            }}
                                            className={`${buttonClass('secondary')} self-start`}
                                        >
                                            Open Day
                                        </button>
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
