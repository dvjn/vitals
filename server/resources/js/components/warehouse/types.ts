/** A kind that is drawn, with the colour it's drawn in. */
export interface Lane {
    source: string;
    kind: string;
    label: string;
    unit: string;
    metric: Metric;
}

export type Metric = 'hr' | 'hrv' | 'sleep' | 'steps' | 'run' | 'walk' | 'ride' | 'other';

/** A stored interval, in seconds from the start of what it's drawn in. */
export interface Span {
    start: number;
    end: number;
    label: string;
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
