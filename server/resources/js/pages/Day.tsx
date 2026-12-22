import { router } from '@inertiajs/react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useKeys } from '@/components/keys';
import { DailyRows, DayActivities, DayHeader, DayKinds } from '@/components/warehouse/DayParts';
import { MonthLedger } from '@/components/warehouse/MonthLedger';
import { Timeline } from '@/components/warehouse/Timeline';
import { type Day, dayHref, type Month, readerTimezone } from '@/components/warehouse/types';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    /** The timezone the day and month are read in. */
    timezone: string;
    /** The date of the latest record. */
    latest: string;
    day: Day;
    month: Month;
}

const only = ['day', 'month', 'timezone', 'latest'];
const keys: [string, string][] = [
    ['←', 'earlier'],
    ['→', 'later'],
    ['L', 'latest'],
];

/** One day of the warehouse: its records on a timeline, and the month around it. */
export default function DayPage({ timezone, latest, day, month }: Props) {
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
        router.get('/days', stated ? { day: stated, tz: readerTimezone() } : { tz: readerTimezone() }, {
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

    return (
        <AppShell title="Day" keys={keys}>
            <div className="flex min-w-0 flex-col gap-2 py-4">
                <DayHeader day={day} timezone={timezone} latest={latest} onPick={pick} />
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
            </div>
        </AppShell>
    );
}
