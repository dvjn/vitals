import { Switch as BaseSwitch, SwitchThumb } from '@ui-sdk/react/switch';
import type { ReactNode } from 'react';
import { buttonRing } from './styles';

/** A setting that takes effect as soon as it's turned on or off. */
export function Switch({
    label,
    hint,
    checked,
    disabled = false,
    onChange,
}: {
    label: string;
    hint?: ReactNode;
    checked: boolean;
    disabled?: boolean;
    onChange: (checked: boolean) => void;
}) {
    return (
        <label className={`flex items-start gap-3 ${disabled ? 'cursor-not-allowed' : 'cursor-pointer'}`}>
            <BaseSwitch
                checked={checked}
                disabled={disabled}
                onCheckedChange={(next) => onChange(next)}
                className={`flex h-6 w-11 flex-none cursor-pointer items-center rounded-sm bg-soft px-1 data-checked:bg-accent data-disabled:cursor-not-allowed data-disabled:opacity-50 ${buttonRing}`}
            >
                <SwitchThumb className="size-4 rounded-xs bg-fg transition-transform motion-reduce:transition-none data-checked:translate-x-5 data-checked:bg-on-accent rtl:data-checked:-translate-x-5" />
            </BaseSwitch>
            <span className="flex flex-col font-semibold">
                {label}
                {hint && <span className="text-meta font-normal text-mute">{hint}</span>}
            </span>
        </label>
    );
}
