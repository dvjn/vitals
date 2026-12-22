import { useId } from 'react';

/**
 * An activity's route as a line in a square, north up, with its start as a
 * ring and its end as a dot. Colour comes from `currentColor`.
 */
export function RouteSketch({
    route,
    className = '',
    strokeWidth = 2.5,
    ends = true,
    behind = 'var(--card)',
}: {
    route: [number, number][] | null;
    className?: string;
    strokeWidth?: number;
    ends?: boolean;
    /** The colour behind the sketch, which fills the start's ring. */
    behind?: string;
}) {
    if (!route || route.length < 2) {
        return (
            <svg viewBox="0 0 100 100" className={className} aria-hidden="true">
                <line x1="20" y1="50" x2="80" y2="50" stroke="currentColor" strokeWidth={strokeWidth} opacity="0.3" />
            </svg>
        );
    }
    const pad = 8;
    const at = ([x, y]: [number, number]) => [pad + x * (100 - 2 * pad), pad + y * (100 - 2 * pad)];
    const points = route.map((p) => at(p).join(',')).join(' ');
    const [sx, sy] = at(route[0]);
    const [ex, ey] = at(route[route.length - 1]);
    return (
        <svg viewBox="0 0 100 100" className={className} aria-hidden="true">
            <polyline
                points={points}
                fill="none"
                stroke="currentColor"
                strokeWidth={strokeWidth}
                strokeLinejoin="round"
                strokeLinecap="round"
                vectorEffect="non-scaling-stroke"
            />
            {ends && (
                <>
                    <circle cx={sx} cy={sy} r="3.2" fill={behind} stroke="currentColor" strokeWidth="1.6" />
                    <circle cx={ex} cy={ey} r="3.2" fill="currentColor" />
                </>
            )}
        </svg>
    );
}

/**
 * A series over the activity's time as a line over a faded area, in
 * `currentColor`, scaled between the series' own lowest and highest values.
 */
export function Trace({ values, className = '' }: { values: number[]; className?: string }) {
    const id = useId();
    const h = 100;
    const w = values.length - 1;
    const lo = Math.min(...values);
    const hi = Math.max(...values);
    const span = hi - lo || 1;
    const y = (v: number) => 4 + (1 - (v - lo) / span) * (h - 8);
    const line = values.map((v, i) => `${i},${y(v).toFixed(2)}`).join(' ');
    return (
        <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" className={className} aria-hidden="true">
            <defs>
                <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0" stopColor="currentColor" stopOpacity="0.3" />
                    <stop offset="1" stopColor="currentColor" stopOpacity="0" />
                </linearGradient>
            </defs>
            <polygon points={`0,${h} ${line} ${w},${h}`} fill={`url(#${id})`} />
            <polyline
                points={line}
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                vectorEffect="non-scaling-stroke"
                strokeLinejoin="round"
            />
        </svg>
    );
}
