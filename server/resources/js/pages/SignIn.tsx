import { useForm } from '@inertiajs/react';
import { Button, buttonClass } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { CentredShell } from '@/layouts/CentredShell';

interface Props {
    /** The instance has no accounts yet: this page makes the first. */
    setup: boolean;
    /** Whether the instance's SSO is configured. */
    sso: boolean;
}

export default function SignIn({ setup, sso }: Props) {
    return (
        <CentredShell
            title={setup ? 'Create First Account' : 'Sign In'}
            lead={setup ? 'This account is the instance admin.' : undefined}
        >
            {setup ? <FirstAccount /> : <PasswordForm sso={sso} />}
        </CentredShell>
    );
}

function PasswordForm({ sso }: { sso: boolean }) {
    const form = useForm({ email: '', password: '' });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login', { onFinish: () => form.reset('password') });
            }}
        >
            <Field label="Email" error={form.errors.email}>
                <TextInput
                    type="email"
                    autoComplete="username"
                    autoFocus
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
            </Field>
            <Field label="Password" error={form.errors.password}>
                <TextInput
                    type="password"
                    autoComplete="current-password"
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                />
            </Field>
            <Button type="submit" variant="primary" disabled={form.processing}>
                Sign In
            </Button>
            {sso && (
                <a href="/auth/oidc" className={buttonClass('secondary')}>
                    Use SSO
                </a>
            )}
        </form>
    );
}

function FirstAccount() {
    const form = useForm({ name: '', email: '', password: '', password_confirmation: '' });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/accounts');
            }}
        >
            <Field label="Name" error={form.errors.name}>
                <TextInput
                    autoComplete="name"
                    autoFocus
                    value={form.data.name}
                    onChange={(e) => form.setData('name', e.target.value)}
                />
            </Field>
            <Field label="Email" error={form.errors.email}>
                <TextInput
                    type="email"
                    autoComplete="username"
                    value={form.data.email}
                    onChange={(e) => form.setData('email', e.target.value)}
                />
            </Field>
            <Field label="Password" hint="At least 8 characters." error={form.errors.password}>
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
            <Button type="submit" variant="primary" disabled={form.processing}>
                Create Account
            </Button>
        </form>
    );
}
