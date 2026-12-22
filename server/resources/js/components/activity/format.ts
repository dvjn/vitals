/** Kinds of activity, which share a colour. */
export type Kind = 'run' | 'walk' | 'ride' | 'other';

/** Fill classes of each kind's colour. */
export const kindFill: Record<Kind, string> = {
    run: 'bg-run',
    walk: 'bg-walk',
    ride: 'bg-ride',
    other: 'bg-other',
};

/** An activity as its file's stored summary has it; a value the file doesn't hold is null. */
export interface Activity {
    id: string;
    name: string;
    sport: string;
    sub_sport: string;
    kind: Kind;
    start_time: string;
    distance_m: number | null;
    timer_seconds: number | null;
    elapsed_seconds: number | null;
    ascent_m: number | null;
    avg_heart_rate: number | null;
    max_heart_rate: number | null;
    has_gps: boolean;
    /** [x, y] points in a unit box, north up. */
    route: [number, number][] | null;
    /** Averages over equal slices of the activity's time: bpm, and m/s. */
    heart_rate: number[] | null;
    speed: number[] | null;
}

/** The sport as the file names it, with its sub-sport when that says more: "trail running". */
export function sportName(a: Pick<Activity, 'sport' | 'sub_sport'>): string {
    const words = (s: string) => s.toLowerCase().replaceAll('_', ' ');
    if (!a.sport) return 'activity';
    if (a.sub_sport && a.sub_sport !== 'generic' && !words(a.sub_sport).includes(words(a.sport))) {
        return `${words(a.sub_sport)} ${words(a.sport)}`;
    }
    return words(a.sport);
}

/** Kilometres, with two decimals under 10 km and one above. */
export function km(metres: number | null | undefined): string {
    if (metres == null) return '–';
    const k = metres / 1000;
    return k.toFixed(k < 10 ? 2 : 1);
}

/** h:mm:ss, or m:ss under an hour. */
export function duration(seconds: number | null | undefined): string {
    if (seconds == null) return '–';
    const s = Math.round(seconds);
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const sec = s % 60;
    const pad = (n: number) => String(n).padStart(2, '0');
    return h > 0 ? `${h}:${pad(m)}:${pad(sec)}` : `${m}:${pad(sec)}`;
}

const dayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short' });
const dateTimeFormat = new Intl.DateTimeFormat(undefined, {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
});

/** "Sat, 13 Dec" in the reader's timezone. */
export function day(iso: string): string {
    return dayFormat.format(new Date(iso));
}

/** "13 Dec 2026, 07:35" in the reader's timezone. */
export function dateTime(iso: string): string {
    return dateTimeFormat.format(new Date(iso));
}
