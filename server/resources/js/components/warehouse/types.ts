import type { Activity } from '@/components/activity/format';

/** A kind drawn on the day's timeline or the month, with the colour it's drawn in. */
export interface Lane {
    source: string;
    kind: string;
    label: string;
    unit: string;
    metric: Metric;
}

export type Metric = 'hr' | 'hrv' | 'sleep' | 'steps' | 'run' | 'walk' | 'ride' | 'other';

/** Sampled values: each point is [slice, lowest, highest] of the samples stored in a five-minute slice. */
export interface Series extends Lane {
    samples: number;
    points: [number, number, number][];
}

/** Amounts as stored: each bar is [start, end, amount], in seconds from the day's start. */
export interface Deltas extends Lane {
    bars: [number, number, number][];
    truncated: boolean;
}

/** A stored interval, in seconds from the day's start. */
export interface Span {
    start: number;
    end: number;
    label: string;
}

export interface Spans extends Lane {
    spans: Span[];
    truncated: boolean;
}

/** A kind's rows recorded in a day, and how many in each quarter hour. */
export interface DayKind {
    source: string;
    kind: string;
    rows: number;
    slots: number[];
}

/** A row a source keeps one of a day, as stored. */
export interface DailyRow {
    source: string;
    kind: string;
    payload: unknown;
}

export interface Day {
    date: string;
    from: string;
    to: string;
    /** The nearest dates before and after with records. */
    earlier: string | null;
    later: string | null;
    kinds: DayKind[];
    series: Series[];
    deltas: Deltas[];
    spans: Spans[];
    dailies: DailyRow[];
    activities: Activity[];
}

export interface Month {
    /** "2026-12" */
    month: string;
    days: string[];
    /** For each kind with rows in the month, the indexes of the days it has rows on. */
    presence: { source: string; kind: string; days: number[] }[];
    /** Each daily kind's stored value on each day, or null. */
    dailies: (Lane & { field: string; values: (number | null)[] })[];
}

/** A measurement's latest day, the days up to it, and the average of the days before it. */
export interface Highlight extends Lane {
    /** The latest day with a value. */
    date: string;
    value: number;
    /** The values of the days ending on `date`, null where a day has none. */
    recent: (number | null)[];
    /** The mean of the values on the seven days before `date`. */
    average: number | null;
    /** The device or app the values are of, when the kind's rows name several. */
    origin: string;
}

/** The latest night's sleep: `value` is its minutes asleep; its stages are in seconds from its start. */
export interface Sleep extends Highlight {
    start: string;
    end: string;
    stages: Span[];
}

export interface Highlights {
    sleep: Sleep | null;
    metrics: Highlight[];
}

/** What the warehouse holds of one kind. */
export interface Stock {
    source: string;
    kind: string;
    /** Records whose latest revision is current. */
    records: number;
    /** Records whose latest revision deleted them. */
    deleted: number;
    /** Every revision stored, current or not. */
    revisions: number;
    first_recorded_at: string | null;
    latest_recorded_at: string | null;
    /** [months since year 0, rows recorded in the month], in UTC. */
    months: [number, number][];
}

export const sourceLabel: Record<string, string> = { strava: 'Strava', 'google-takeout': 'Google Takeout' };

/** Text classes of each metric's colour; fills and strokes take `currentColor`. */
export const metricText: Record<Metric, string> = {
    hr: 'text-hr',
    hrv: 'text-hrv',
    sleep: 'text-sleep',
    steps: 'text-steps',
    run: 'text-run',
    walk: 'text-walk',
    ride: 'text-ride',
    other: 'text-other',
};

/** The reader's timezone, which days are read in. */
export const readerTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';

/** Where a kind's stored rows are listed: the whole kind, or a day of it in the reader's timezone. */
export function recordsHref(source: string, kind: string, day?: string): string {
    const params = new URLSearchParams({ source, kind });
    if (day) {
        params.set('day', day);
        params.set('tz', readerTimezone());
    }
    return `/records?${params.toString()}`;
}

/** Where a day is shown in the reader's timezone. */
export function dayHref(day: string): string {
    return `/days?${new URLSearchParams({ day, tz: readerTimezone() }).toString()}`;
}
