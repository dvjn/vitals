import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';
import { CopyValue } from '@/components/CopyValue';
import { PageBody, PageSection } from '@/components/PageBody';
import { ReadOnly } from '@/components/ReadOnly';
import { adminSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { Switch } from '@/components/ui/switch';
import { AppShell } from '@/layouts/AppShell';
import type { SharedProps } from '@/types';

type Setting = 'issuer' | 'client_id' | 'client_secret' | 'redirect_uri' | 'auto_provision';

interface InstanceSSO {
    issuer: string;
    client_id: string;
    secret_set: boolean;
    redirect_uri: string;
    auto_provision: boolean;
    /** The environment variable of each setting the environment sets. */
    locked: Partial<Record<Setting, string>>;
    read_only: boolean;
    /** Whether the provider has all it needs to sign people in. */
    configured: boolean;
    /** Whether any of it is saved here, rather than set by the environment. */
    stored: boolean;
}

interface PasswordSignIn {
    on: boolean;
    /** The environment variable that sets it, if one does. */
    locked: string;
}

export default function SignIn({ sso, password_sign_in }: { sso: InstanceSSO; password_sign_in: PasswordSignIn }) {
    return (
        <AppShell section={adminSection}>
            <PageBody>
                <Methods sso={sso} passwords={password_sign_in} />
                <Provider key={sso.stored || sso.configured ? 'saved' : 'new'} sso={sso} />
                <NewAccounts sso={sso} />
                {sso.stored && <RemoveProvider />}
            </PageBody>
        </AppShell>
    );
}

/** Says which environment variable sets a setting, so it can't be changed here. */
function SetBy({ variable }: { variable: string }) {
    return (
        <>
            Set by <code className="font-mono">{variable}</code>
        </>
    );
}

function FormError({ message }: { message?: string }) {
    return message ? (
        <p role="alert" className="text-danger">
            {message}
        </p>
    ) : null;
}

/** The ways people sign in: OIDC, and passwords, which go off only while OIDC is set up. */
function Methods({ sso, passwords }: { sso: InstanceSSO; passwords: PasswordSignIn }) {
    const { errors } = usePage<SharedProps>().props;
    const hint = passwords.locked ? (
        <SetBy variable={passwords.locked} />
    ) : !sso.configured ? (
        'Needs OIDC to turn off.'
    ) : passwords.on ? (
        'On: accounts with a password can sign in with it.'
    ) : (
        'Off: everyone signs in with OIDC and passwords can’t be set.'
    );
    return (
        <PageSection title="Methods">
            <div className="flex flex-col gap-1">
                <span className="font-semibold">OIDC</span>
                {sso.configured ? (
                    <span className="flex min-w-0 flex-col text-meta text-mute">
                        Connected to
                        <code className="truncate font-mono" title={sso.issuer}>
                            {sso.issuer}
                        </code>
                    </span>
                ) : (
                    <span className="text-meta text-mute">Not set up</span>
                )}
            </div>
            <Switch
                label="Allow password sign-in"
                hint={hint}
                disabled={!!passwords.locked || (!sso.configured && passwords.on)}
                checked={passwords.on}
                onChange={(on) => router.put('/admin/sign-in/passwords', { on }, { preserveScroll: true })}
            />
            <FormError message={errors.on} />
        </PageSection>
    );
}

function Provider({ sso }: { sso: InstanceSSO }) {
    const { locked } = sso;
    const saved = sso.stored || sso.configured;
    const readOnly = !!(locked.issuer && locked.client_id && locked.client_secret);
    const form = useForm({ issuer: sso.issuer, client_id: sso.client_id, client_secret: '' });
    const hint = (setting: Setting, otherwise?: string) =>
        locked[setting] ? <SetBy variable={locked[setting]} /> : otherwise;
    return (
        <PageSection
            title="OIDC provider"
            lead={
                <>
                    An OpenID Connect provider. Register the redirect URI with it, then enter what it gives you.
                    {readOnly && (
                        <span className="mt-1 block">
                            <ReadOnly why="Set by the environment" />
                        </span>
                    )}
                </>
            }
        >
            <form
                className="flex md:max-w-sm flex-col gap-3"
                onSubmit={(e) => {
                    e.preventDefault();
                    if (form.processing || readOnly) return;
                    form.put('/admin/sign-in/provider', {
                        preserveScroll: true,
                        onSuccess: () => {
                            form.setDefaults({ ...form.data, client_secret: '' });
                            form.setData('client_secret', '');
                        },
                    });
                }}
            >
                <div className="flex flex-col gap-1">
                    <CopyValue caption="Redirect URI" label="redirect URI" value={sso.redirect_uri} />
                    {locked.redirect_uri && (
                        <span className="text-meta text-mute">
                            <SetBy variable={locked.redirect_uri} />
                        </span>
                    )}
                </div>
                <Field label="Issuer URL" hint={hint('issuer')} error={form.errors.issuer}>
                    <TextInput
                        placeholder="https://"
                        disabled={!!locked.issuer}
                        value={form.data.issuer}
                        onChange={(e) => form.setData('issuer', e.target.value)}
                    />
                </Field>
                <Field label="Client ID" hint={hint('client_id')} error={form.errors.client_id}>
                    <TextInput
                        disabled={!!locked.client_id}
                        value={form.data.client_id}
                        onChange={(e) => form.setData('client_id', e.target.value)}
                    />
                </Field>
                <Field
                    label="Client secret"
                    hint={hint('client_secret', sso.secret_set ? 'Set. Blank keeps it.' : 'Not set.')}
                    error={form.errors.client_secret}
                >
                    <TextInput
                        type="password"
                        autoComplete="off"
                        disabled={!!locked.client_secret}
                        value={form.data.client_secret}
                        onChange={(e) => form.setData('client_secret', e.target.value)}
                    />
                </Field>
                {!readOnly && (
                    <Button
                        type="submit"
                        variant="primary"
                        className="self-start"
                        disabled={form.processing || (saved && !form.isDirty)}
                    >
                        {saved ? 'Save' : 'Add Provider'}
                    </Button>
                )}
            </form>
        </PageSection>
    );
}

/** Whether OIDC makes an account for someone new. */
function NewAccounts({ sso }: { sso: InstanceSSO }) {
    const { errors } = usePage<SharedProps>().props;
    const locked = sso.locked.auto_provision;
    return (
        <PageSection title="New accounts">
            <Switch
                label="Create an account on first sign-in"
                hint={
                    locked ? (
                        <SetBy variable={locked} />
                    ) : !sso.configured ? (
                        'Needs OIDC.'
                    ) : (
                        'Someone the provider signs in gets an account, if no account uses their verified email. Off, only existing accounts sign in.'
                    )
                }
                disabled={!!locked || !sso.configured}
                checked={sso.auto_provision}
                onChange={(on) => router.put('/admin/sign-in/new-accounts', { on }, { preserveScroll: true })}
            />
            <FormError message={errors.new_accounts} />
        </PageSection>
    );
}

/** Removes the saved provider, after a confirmation. */
function RemoveProvider() {
    const { errors } = usePage<SharedProps>().props;
    const [confirming, setConfirming] = useState(false);
    return (
        <PageSection
            title="Remove provider"
            lead="Forgets the saved provider. Accounts stay, and people sign in with passwords."
        >
            {confirming ? (
                <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold">Remove the provider?</span>
                    <Button
                        variant="danger"
                        onClick={() =>
                            router.delete('/admin/sign-in/provider', {
                                preserveScroll: true,
                                onFinish: () => setConfirming(false),
                            })
                        }
                    >
                        Remove Provider
                    </Button>
                    <Button onClick={() => setConfirming(false)}>Cancel</Button>
                </div>
            ) : (
                <Button variant="danger" className="self-start" onClick={() => setConfirming(true)}>
                    Remove Provider
                </Button>
            )}
            <FormError message={errors.provider} />
        </PageSection>
    );
}
