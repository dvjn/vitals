import type { ReactNode } from 'react';

/** A column's name, or its name with classes for its header cell, such as one that hides it on phones. */
export type Column = string | { label: string; className: string };

/**
 * Rows under hairlines, with column names in spaced capitals; `empty` shows when there are no
 * rows. A table wider than its section scrolls sideways inside it.
 */
export function Table({ head, empty, children }: { head: Column[]; empty?: string; children: ReactNode }) {
    return (
        <div className="-mx-2 overflow-x-auto px-2">
            <table className="w-full border-collapse">
                <thead>
                    <tr className="h-control border-b-2 border-line text-left">
                        {head.map((h, i) => {
                            const { label, className } = typeof h === 'string' ? { label: h, className: '' } : h;
                            return (
                                <th key={label || i} scope="col" className={`pr-4 type-label ${className}`}>
                                    {label}
                                </th>
                            );
                        })}
                    </tr>
                </thead>
                <tbody>
                    {children}
                    {empty && (
                        <tr>
                            <td colSpan={head.length} className="h-control text-mute">
                                {empty}
                            </td>
                        </tr>
                    )}
                </tbody>
            </table>
        </div>
    );
}

export const row = 'h-control border-b border-line';
