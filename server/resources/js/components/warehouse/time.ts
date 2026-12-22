/** Dates here are "2026-12-13" strings: calendar days, whatever the timezone. */

const utc = (date: string) => new Date(`${date}T12:00:00Z`);

const longFormat = new Intl.DateTimeFormat(undefined, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    timeZone: 'UTC',
});
const shortFormat = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' });
const fullFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeZone: 'UTC' });
const monthFormat = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric', timeZone: 'UTC' });
const weekdayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'narrow', timeZone: 'UTC' });

/** "Sun, 13 Dec 2026" */
export const longDate = (date: string) => longFormat.format(utc(date));
/** "13 Dec" */
export const shortDate = (date: string) => shortFormat.format(utc(date));
/** "Sunday, 13 December 2026" */
export const fullDate = (date: string) => fullFormat.format(utc(date));
/** "December 2026", of a date or a "2026-12" month. */
export const monthName = (date: string) => monthFormat.format(utc(date.length === 7 ? `${date}-01` : date));
/** "S" */
export const weekday = (date: string) => weekdayFormat.format(utc(date));
/** Whether the date is a Saturday or Sunday. */
export const weekend = (date: string) => [0, 6].includes(utc(date).getUTCDay());

export function addDays(date: string, days: number): string {
    const at = utc(date);
    at.setUTCDate(at.getUTCDate() + days);
    return at.toISOString().slice(0, 10);
}

/** The date of a "months since year 0" count's first day. */
export const monthStart = (month: number) =>
    `${String(Math.floor(month / 12)).padStart(4, '0')}-${String((month % 12) + 1).padStart(2, '0')}-01`;

/** The "months since year 0" count of a date. */
export const monthOf = (date: string) => Number(date.slice(0, 4)) * 12 + Number(date.slice(5, 7)) - 1;

/** A clock in a timezone: "14:35" of a moment. */
export function clockIn(timezone: string): (at: Date) => string {
    const format = new Intl.DateTimeFormat(undefined, {
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
        timeZone: timezone,
    });
    return (at) => format.format(at);
}

/** "13 Dec 2026, 07:35:02" of a moment in a timezone. */
export function stampIn(timezone: string): (iso: string) => string {
    const format = new Intl.DateTimeFormat(undefined, {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
        hourCycle: 'h23',
        timeZone: timezone,
    });
    return (iso) => format.format(new Date(iso));
}

/** A stored number as text: whole when it is, else up to two decimals. */
export function amount(v: number): string {
    return Number.isInteger(v) ? v.toLocaleString() : v.toLocaleString(undefined, { maximumFractionDigits: 2 });
}
