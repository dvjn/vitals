import { Button as BaseButton } from '@ui-sdk/react/button';
import type { ComponentProps, ReactNode } from 'react';
import { buttonRing } from './styles';

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger';

const looks: Record<Variant, string> = {
    primary: 'slant rounded-sm border-accent bg-accent px-6 text-on-accent hover:brightness-105',
    secondary: 'rounded-control border-line bg-transparent px-4 text-fg hover:bg-soft',
    ghost: 'rounded-control border-transparent bg-transparent px-3 text-mute hover:bg-soft hover:text-fg',
    danger: 'rounded-control border-line bg-transparent px-4 text-danger hover:bg-soft',
};

export const buttonClass = (variant: Variant = 'secondary') =>
    `inline-flex h-control cursor-pointer items-center justify-center gap-2 border-2 font-display text-base font-bold tracking-wider whitespace-nowrap uppercase italic ${buttonRing} data-disabled:cursor-default data-disabled:opacity-50 data-pending:cursor-wait ${looks[variant]}`;

type ButtonProps = Omit<ComponentProps<typeof BaseButton>, 'className'> & {
    variant?: Variant;
    hint?: string;
    className?: string;
};

export function Button({ variant = 'secondary', hint, className = '', children, ...rest }: ButtonProps) {
    return (
        <BaseButton className={`${buttonClass(variant)} ${className}`} {...rest}>
            <span className={`inline-flex items-center gap-1.5 ${variant === 'primary' ? 'unslant' : ''}`}>
                {children as ReactNode}
            </span>
            {hint && (
                <span className={`inline-flex max-md:hidden ${variant === 'primary' ? 'unslant' : ''}`}>
                    <Kbd onAccent={variant === 'primary'}>{hint}</Kbd>
                </span>
            )}
        </BaseButton>
    );
}

type IconButtonProps = Omit<ComponentProps<typeof BaseButton>, 'className' | 'aria-label'> & {
    label: string;
    active?: boolean;
    className?: string;
};

export function IconButton({ label, active = false, className = '', children, ...rest }: IconButtonProps) {
    return (
        <BaseButton
            aria-label={label}
            className={`inline-flex h-8 w-8 flex-none cursor-pointer items-center justify-center rounded-control ${buttonRing} ${active ? 'bg-accent text-on-accent' : 'text-mute hover:bg-soft hover:text-fg'} ${className}`}
            {...rest}
        >
            {children as ReactNode}
        </BaseButton>
    );
}

export function Kbd({ children, onAccent = false }: { children: ReactNode; onAccent?: boolean }) {
    return (
        <kbd
            className={`inline-flex h-5 min-w-5 items-center justify-center rounded-sm px-1 font-sans text-meta font-semibold not-italic normal-case ${onAccent ? 'bg-on-accent/15 text-on-accent' : 'border border-line-strong text-fg'}`}
        >
            {children}
        </kbd>
    );
}
