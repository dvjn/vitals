import type { ReactNode } from 'react';
import { Trace } from './charts';
import { type Activity, duration } from './format';

export function Label({ children, className = '' }: { children: ReactNode; className?: string }) {
    return <div className={`type-label ${className}`}>{children}</div>;
}

/** A number in display type with its unit beside it. */
export function Num({ value, unit, className = '' }: { value: string; unit?: string; className?: string }) {
    return (
        <span className={`type-display whitespace-nowrap ${className}`}>
            {value}
            {unit && <span className="ml-1 font-display text-[0.45em] font-bold not-italic opacity-60">{unit}</span>}
        </span>
    );
}

/** The summary values a file holds, in the order pages show them. */
export function facts(a: Activity): [string, string, string?][] {
    const bpm = (v: number | null) => (v == null ? '–' : String(v));
    return [
        ['Moving', duration(a.timer_seconds)],
        ['Elapsed', duration(a.elapsed_seconds)],
        ['Avg HR', bpm(a.avg_heart_rate), a.avg_heart_rate == null ? undefined : 'bpm'],
        ['Max HR', bpm(a.max_heart_rate), a.max_heart_rate == null ? undefined : 'bpm'],
        ['Climb', a.ascent_m == null ? '–' : String(Math.round(a.ascent_m)), a.ascent_m == null ? undefined : 'm'],
    ];
}

/** An activity's heart rate and speed over its time, as downsampled from its file. */
export function Series({ activity: a }: { activity: Activity }) {
    const hr = a.heart_rate && a.heart_rate.length > 1 ? a.heart_rate : null;
    const speed = a.speed && a.speed.length > 1 ? a.speed : null;
    return (
        <>
            {hr ? (
                <Chart
                    label="Heart rate"
                    unit="bpm"
                    values={hr}
                    show={(v) => String(Math.round(v))}
                    className="text-hr"
                />
            ) : (
                <Missing label="Heart rate" />
            )}
            {speed ? (
                <Chart
                    label="Speed"
                    unit="km/h"
                    values={speed}
                    show={(v) => (v * 3.6).toFixed(1)}
                    className="text-accent-text"
                />
            ) : (
                <Missing label="Speed" />
            )}
            {(hr || speed) && (
                <div className="mt-auto flex flex-col gap-1">
                    <div className="flex justify-between type-label text-[0.6875rem]">
                        <span>0:00</span>
                        <span>{duration(a.elapsed_seconds ?? a.timer_seconds)}</span>
                    </div>
                    <p className="text-meta text-mute">
                        Each point is the average of an equal slice of the activity’s time.
                    </p>
                </div>
            )}
        </>
    );
}

function Chart({
    label,
    unit,
    values,
    show,
    className,
}: {
    label: string;
    unit: string;
    values: number[];
    show: (v: number) => string;
    className: string;
}) {
    return (
        <div className="flex flex-col gap-1.5">
            <Label>{label}</Label>
            <div className="flex gap-2">
                <Trace values={values} className={`h-24 min-w-0 flex-1 ${className}`} />
                <div className="flex w-16 flex-none flex-col justify-between text-right text-meta text-mute">
                    <span>
                        {show(Math.max(...values))} {unit}
                    </span>
                    <span>
                        {show(Math.min(...values))} {unit}
                    </span>
                </div>
            </div>
        </div>
    );
}

function Missing({ label }: { label: string }) {
    return (
        <div className="flex flex-col gap-1.5">
            <Label>{label}</Label>
            <p className="text-mute">Not in the file.</p>
        </div>
    );
}

export function Stat({
    label,
    value,
    unit,
    className = '',
}: {
    label: string;
    value: string;
    unit?: string;
    className?: string;
}) {
    return (
        <span className={`block w-20 flex-none text-right ${className}`}>
            <span className="block type-label text-[0.6875rem]">{label}</span>
            <Num value={value} unit={unit} className="text-xl" />
        </span>
    );
}
