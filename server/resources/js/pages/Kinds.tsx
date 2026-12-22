import { router } from '@inertiajs/react';
import { Coverage, Inventory, type LastImport } from '@/components/warehouse/Inventory';
import { dayHref, type Stock } from '@/components/warehouse/types';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    /** Each source's latest import. */
    imports: LastImport[];
    /** Every kind held, with its counts; it arrives after the page. */
    inventory?: Stock[];
}

const open = (date: string) => router.visit(dayHref(date));

/** Everything the warehouse holds: its sources over the years, and every kind, each opening its stored rows. */
export default function Kinds({ imports, inventory }: Props) {
    return (
        <AppShell title="Records">
            <div className="flex min-w-0 flex-col gap-2 py-4">
                <Coverage stock={inventory} onPick={open} />
                <Inventory stock={inventory} imports={imports} onPick={open} />
            </div>
        </AppShell>
    );
}
