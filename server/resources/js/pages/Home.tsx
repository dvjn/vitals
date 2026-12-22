import { Link, router } from '@inertiajs/react';
import { ArrowRight, ChevronDown } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { RouteSketch } from '@/components/activity/charts';
import { type Activity, dateTime, duration, kindFill, km, sportName } from '@/components/activity/format';
import { facts, Label, Num, Series, Stat } from '@/components/activity/parts';
import { buttonClass } from '@/components/ui/button';
import { card, focusRing } from '@/components/ui/styles';
import { Highlights } from '@/components/warehouse/Highlights';
import { type Highlights as Held, readerTimezone } from '@/components/warehouse/types';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    /** Whether the warehouse holds nothing. */
    empty: boolean;
    /** The timezone days are read in. */
    timezone: string;
    highlights: Held;
    /** The latest activities, newest first, with their routes and series. */
    recent: Activity[];
}

export default function Home({ empty, timezone, highlights, recent }: Props) {
    // Days are read in the reader's timezone, which a visit without one learns here.
    const asked = useRef(false);
    useEffect(() => {
        if (asked.current || readerTimezone() === timezone) return;
        asked.current = true;
        router.get(
            '/',
            { tz: readerTimezone() },
            { only: ['highlights', 'timezone'], preserveState: true, preserveScroll: true, replace: true },
        );
    }, [timezone]);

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
                            <span className="unslant">Go to Imports</span>
                        </Link>
                    </section>
                </div>
            </AppShell>
        );
    }
    const [latest, ...earlier] = recent;
    return (
        <AppShell title="Home">
            <div className="flex min-w-0 flex-col gap-2 py-4">
                <Highlights held={highlights} timezone={timezone} />
                {latest && (
                    <div className="grid min-w-0 grid-cols-1 gap-2 lg:grid-cols-3">
                        <Latest activity={latest} className="lg:col-span-2" />
                        <section
                            className={`flex min-w-0 flex-col gap-5 ${card}`}
                            aria-label={`${latest.name}: heart rate and speed`}
                        >
                            <Series activity={latest} />
                        </section>
                    </div>
                )}
                <Recent activities={earlier} />
                <Link
                    href="/records"
                    className={`flex h-row items-center gap-1 self-start type-label hover:text-fg ${focusRing}`}
                >
                    All records <ArrowRight size={14} />
                </Link>
            </div>
        </AppShell>
    );
}

/** The latest activity, leading the page: its distance, its file's summary and its route. */
function Latest({ activity: a, className }: { activity: Activity; className: string }) {
    return (
        <section
            aria-label="Latest activity"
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
                    <dl className="grid grid-cols-3 gap-x-4 gap-y-3 border-t-2 border-on-accent pt-3 pr-6 sm:grid-cols-5">
                        {facts(a).map(([label, value, unit]) => (
                            <div key={label} className="min-w-0">
                                <dt className="type-label text-on-accent/70">{label}</dt>
                                <dd>
                                    <Num value={value} unit={unit} className="text-2xl" />
                                </dd>
                            </div>
                        ))}
                    </dl>
                </div>
                <RouteSketch
                    route={a.route}
                    behind="var(--accent)"
                    className="size-28 flex-none max-sm:absolute max-sm:top-3 max-sm:right-3 max-sm:size-20 sm:size-48"
                />
            </div>
        </section>
    );
}

/** The activities before the latest; each opens to its route and series. */
function Recent({ activities }: { activities: Activity[] }) {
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
                                className={`flex w-full min-w-0 cursor-pointer items-center gap-3 rounded-control py-2 text-left hover:bg-soft ${focusRing}`}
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
