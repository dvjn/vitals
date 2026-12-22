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

/** "Sun, 13 Dec 2026" */
export const longDate = (date: string) => longFormat.format(utc(date));
/** "13 Dec" */
export const shortDate = (date: string) => shortFormat.format(utc(date));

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
