import { SegmentedControl, SegmentedControlIndicator, SegmentedControlItem } from '@ui-sdk/react/segmented-control';
import { buttonRing } from './styles';

/**
 * One of a few choices, as a row of buttons with the choice filled accent. Put
 * it in a `Field`, whose label names it.
 */
export function Segmented<T extends string>({
    value,
    options,
    onChange,
}: {
    value: T;
    options: { value: T; label: string }[];
    onChange: (value: T) => void;
}) {
    return (
        <SegmentedControl
            value={value}
            onValueChange={(next) => next && onChange(next as T)}
            className="relative isolate flex w-full rounded-control bg-soft px-2 py-1 md:inline-flex md:w-auto"
        >
            <SegmentedControlIndicator className="absolute top-(--segmented-control-indicator-top) left-(--segmented-control-indicator-left) -z-10 h-(--segmented-control-indicator-height) w-(--segmented-control-indicator-width) slant rounded-sm bg-accent transition-all duration-200 not-data-visible:hidden data-[activation-direction=none]:transition-none motion-reduce:transition-none" />
            {options.map((o) => (
                <SegmentedControlItem
                    key={o.value}
                    value={o.value}
                    className={`flex h-8 flex-1 cursor-pointer items-center justify-center rounded-sm px-4 font-display text-base font-bold tracking-wider whitespace-nowrap uppercase italic ${buttonRing} text-mute hover:text-fg data-checked:text-on-accent`}
                >
                    {o.label}
                </SegmentedControlItem>
            ))}
        </SegmentedControl>
    );
}
