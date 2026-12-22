import { useForm } from '@inertiajs/react';
import { BookOpen, PencilLine } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { card } from '@/components/ui/styles';
import { CentredShell } from '@/layouts/CentredShell';

interface Scope {
    name: string;
    label: string;
}

interface Props {
    /** The authorization request this answers, kept in the session. */
    request: string;
    client: string;
    /** Where the answer goes: the redirect URI's host, or its scheme for an app. */
    target: string;
    scopes: Scope[];
}

const icons: Record<string, typeof BookOpen> = { 'health:read': BookOpen, 'health:write': PencilLine };

export default function Authorize({ request, client, target, scopes }: Props) {
    const form = useForm({ request, allow: false });
    const answer = (allow: boolean) => {
        if (form.processing) return;
        form.transform((data) => ({ ...data, allow }));
        form.post('/oauth/authorize');
    };
    return (
        <CentredShell
            title="Connect App"
            lead={
                <>
                    <span className="font-semibold text-fg">{client}</span> wants access to your Vitals account.
                </>
            }
        >
            <div className={`flex flex-col gap-3 ${card}`}>
                <span className="type-label">It will be able to</span>
                <ul className="flex flex-col gap-2">
                    {scopes.map((s) => {
                        const Icon = icons[s.name] ?? BookOpen;
                        return (
                            <li key={s.name} className="flex items-center gap-3">
                                <Icon size={16} aria-hidden="true" className="flex-none text-accent-text" />
                                <span>{s.label}</span>
                            </li>
                        );
                    })}
                </ul>
                <p className="text-meta break-all text-mute">
                    Sends you back to <code className="font-mono">{target}</code>
                </p>
            </div>
            <div className="flex flex-col gap-2">
                <Button variant="primary" disabled={form.processing} onClick={() => answer(true)}>
                    Allow
                </Button>
                <Button variant="ghost" disabled={form.processing} onClick={() => answer(false)}>
                    Deny
                </Button>
            </div>
        </CentredShell>
    );
}
