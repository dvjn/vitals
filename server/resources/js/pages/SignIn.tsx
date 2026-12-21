import { Link, useForm, usePage } from '@inertiajs/react';
import { Button, buttonClass } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { CentredShell } from '@/layouts/CentredShell';
import type { SharedProps } from '@/types';

interface Props {
    /** The instance has no accounts yet: this page makes the first. */
    setup: boolean;
    /** Signing in asks for the email first, then, if the account signs in with one, the password. */
    step: 'email' | 'password';
    /** The email the first step took, if any. */
    email: string;
    /** Whether the instance's OIDC provider is configured. */
    sso?: boolean;
}

export default function SignIn({ setup, step, email, sso = false }: Props) {
    const { passwords } = usePage<SharedProps>().props;
    if (setup) {
        return (
            <CentredShell
                title="Create First Account"
                lead={
                    sso ? 'The first person to sign in is the instance admin.' : 'This account is the instance admin.'
                }
            >
                {sso ? (
                    <a href="/auth/oidc" className={buttonClass('primary')}>
                        Sign In
                    </a>
                ) : (
                    <FirstAccount />
                )}
            </CentredShell>
        );
    }
    return (
        <CentredShell title="Sign In">
            {!passwords && sso ? (
                <a href="/auth/oidc" className={buttonClass('primary')}>
                    Sign In
                </a>
            ) : step === 'password' ? (
                <PasswordStep email={email} />
            ) : (
                <EmailStep email={email} sso={sso} />
            )}
        </CentredShell>
    );
}

function EmailStep({ email, sso }: { email: string; sso: boolean }) {
    const form = useForm({ email });
    return (
        <div className="flex flex-col gap-3">
            <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (!form.processing) form.post('/login/email');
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
                <Button type="submit" variant="primary" disabled={form.processing}>
                    Continue
                </Button>
            </form>
            {sso && (
                <>
                    <div className="type-label flex items-center gap-3 before:h-px before:flex-1 before:bg-line after:h-px after:flex-1 after:bg-line">
                        or
                    </div>
                    <a href="/auth/oidc" className={buttonClass('secondary')}>
                        Sign In with OIDC
                    </a>
                </>
            )}
        </div>
    );
}

function PasswordStep({ email }: { email: string }) {
    const form = useForm({ email, password: '' });
    return (
        <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
                e.preventDefault();
                if (!form.processing) form.post('/login', { onFinish: () => form.reset('password') });
            }}
        >
            <div className="flex min-w-0 items-center gap-3 rounded-control bg-card px-3 py-2">
                <span className="min-w-0 flex-1 truncate font-semibold">{email}</span>
                <Link href="/login" className="type-label hover:text-fg">
                    Change
                </Link>
            </div>
            {form.errors.email && (
                <p role="alert" className="text-danger">
                    {form.errors.email}
                </p>
            )}
            <input type="email" name="email" autoComplete="username" value={email} readOnly hidden />
            <Field label="Password" error={form.errors.password}>
                <TextInput
                    type="password"
                    autoComplete="current-password"
                    autoFocus
                    value={form.data.password}
                    onChange={(e) => form.setData('password', e.target.value)}
                />
            </Field>
            <Button type="submit" variant="primary" disabled={form.processing}>
                Sign In
            </Button>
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
