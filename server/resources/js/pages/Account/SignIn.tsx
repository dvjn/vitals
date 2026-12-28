import { useForm, usePage } from '@inertiajs/react';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';
import type { SharedProps } from '@/types';

interface Identity {
    issuer: string;
    subject: string;
    linked_at: string;
}

const linkedDate = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });

export default function SignIn({ hasPassword, identities }: { hasPassword: boolean; identities: Identity[] }) {
    const { passwords } = usePage<SharedProps>().props;
    return (
        <AppShell section={accountSection}>
            <PageBody>
                {passwords && <Password hasPassword={hasPassword} />}
                <PageSection title="OIDC">
                    {identities.length === 0 ? (
                        <p className="text-mute">Not linked; signing in with OIDC links it.</p>
                    ) : (
                        <ul className="flex flex-col gap-3">
                            {identities.map((i) => (
                                <li key={`${i.issuer} ${i.subject}`} className="flex min-w-0 flex-col gap-0.5">
                                    <code className="min-w-0 font-mono font-semibold break-all">{i.issuer}</code>
                                    <span className="min-w-0 text-meta break-all text-mute">
                                        {i.subject} · linked {linkedDate.format(new Date(i.linked_at))}
                                    </span>
                                </li>
                            ))}
                        </ul>
                    )}
                </PageSection>
            </PageBody>
        </AppShell>
    );
}

function Password({ hasPassword }: { hasPassword: boolean }) {
    const form = useForm({ current_password: '', password: '', password_confirmation: '' });
    return (
        <PageSection title="Password" lead={hasPassword ? undefined : 'No password. This account signs in with OIDC.'}>
            <form
                className="flex md:max-w-sm flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (form.processing) return;
                    form.put('/account/sign-in/password', {
                        preserveScroll: true,
                        onSuccess: () =>
                            toast.success(hasPassword ? 'Password changed' : 'Password set', {
                                description: 'Your other devices are signed out.',
                            }),
                        onFinish: () => form.reset(),
                    });
                }}
            >
                {hasPassword && (
                    <Field label="Current password" error={form.errors.current_password}>
                        <TextInput
                            type="password"
                            autoComplete="current-password"
                            value={form.data.current_password}
                            onChange={(e) => form.setData('current_password', e.target.value)}
                        />
                    </Field>
                )}
                <Field label="New password" hint="At least 8 characters." error={form.errors.password}>
                    <TextInput
                        type="password"
                        autoComplete="new-password"
                        value={form.data.password}
                        onChange={(e) => form.setData('password', e.target.value)}
                    />
                </Field>
                <Field label="Confirm password" error={form.errors.password_confirmation}>
                    <TextInput
                        type="password"
                        autoComplete="new-password"
                        value={form.data.password_confirmation}
                        onChange={(e) => form.setData('password_confirmation', e.target.value)}
                    />
                </Field>
                <Button type="submit" variant="primary" disabled={form.processing} className="self-start">
                    {hasPassword ? 'Change Password' : 'Set a Password'}
                </Button>
            </form>
        </PageSection>
    );
}
