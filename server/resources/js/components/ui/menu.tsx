import { Menu as BaseMenu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from '@ui-sdk/react/menu';
import { Check, type LucideIcon } from 'lucide-react';
import { Fragment, type ReactElement } from 'react';
import { Kbd } from './button';
import { fade, item, popup } from './styles';

export interface MenuAction {
    label: string;
    onSelect: () => void;
    disabled?: boolean;
    current?: boolean;
    separated?: boolean;
    danger?: boolean;
    icon?: LucideIcon;
    /** The command's shortcut key, shown as a keycap at the end. */
    hint?: string;
}

/**
 * A leading column, shared by every item, holds the current item's check or an
 * action's icon; a shortcut key trails. The current item is also amber text.
 */
export function Menu({
    trigger,
    actions,
    empty,
    open,
    onOpenChange,
    fit = false,
    shortcut,
}: {
    /** A key that opens the menu from anywhere, focusing its first item. */
    shortcut?: string;
    /** Inside the trigger's width, with a margin each side, such as under a full-width row. */
    fit?: boolean;
    trigger?: ReactElement;
    actions: MenuAction[];
    empty?: string;
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
}) {
    const lead = actions.some((a) => a.icon || a.current);
    return (
        <BaseMenu open={open} onOpenChange={onOpenChange && ((next) => onOpenChange(next))}>
            {trigger && <MenuTrigger render={trigger} shortcut={shortcut} />}
            <MenuContent
                collisionPadding={16}
                alignOffset={fit ? 8 : undefined}
                sideOffset={fit ? 8 : undefined}
                className={`${popup} ${fade} text-left ${fit ? 'w-anchor-inset' : 'min-w-(--anchor-width)'}`}
            >
                {actions.length === 0 && empty && <p className="px-2 py-1.5 text-mute">{empty}</p>}
                {actions.map((a) => (
                    <Fragment key={a.label}>
                        {a.separated && <MenuSeparator className="-mx-1 my-1 h-px bg-line" />}
                        <MenuItem
                            disabled={a.disabled}
                            onSelect={a.onSelect}
                            aria-current={a.current ? 'page' : undefined}
                            className={`${item} ${a.danger ? 'text-danger' : a.current ? 'text-accent-text' : ''}`}
                        >
                            {lead && (
                                <span
                                    aria-hidden="true"
                                    className={`flex w-4 flex-none items-center ${a.current ? 'text-accent-text' : a.danger ? '' : 'text-mute'}`}
                                >
                                    {a.current ? <Check size={16} /> : a.icon && <a.icon size={16} />}
                                </span>
                            )}
                            <span className="flex-1 truncate">{a.label}</span>
                            {a.hint && (
                                <span className="ml-4">
                                    <Kbd>{a.hint}</Kbd>
                                </span>
                            )}
                        </MenuItem>
                    </Fragment>
                ))}
            </MenuContent>
        </BaseMenu>
    );
}
