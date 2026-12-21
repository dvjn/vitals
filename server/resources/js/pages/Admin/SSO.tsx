import { router, useForm, usePage } from '@inertiajs/react';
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

export default function SSO({ sso, password_sign_in }: { sso: InstanceSSO; password_sign_in: PasswordSignIn }) {
    return (
        <AppShell section={adminSection}>
            <PageBody>
                <Provider key={sso.stored || sso.configured ? 'saved' : 'new'} sso={sso} />
                <Passwords setting={password_sign_in} sso={sso.configured} />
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

/** Whether passwords sign people in, which goes off only while SSO is configured. */
function Passwords({ setting, sso }: { setting: PasswordSignIn; sso: boolean }) {
    const { errors } = usePage<SharedProps>().props;
    const hint = setting.locked ? (
        <SetBy variable={setting.locked} />
    ) : !sso ? (
        'Set up SSO above to turn this off.'
    ) : setting.on ? (
        'Off, everyone signs in with SSO, and passwords can’t be set.'
    ) : (
        'Everyone signs in with SSO.'
    );
    return (
        <PageSection title="Passwords">
            <Switch
                label="Password sign-in"
                hint={hint}
                disabled={!!setting.locked || (!sso && setting.on)}
                checked={setting.on}
                onChange={(on) => router.put('/admin/sso/passwords', { on }, { preserveScroll: true })}
            />
            {errors.on && (
                <p role="alert" className="text-danger">
                    {errors.on}
                </p>
            )}
        </PageSection>
    );
}

function Provider({ sso }: { sso: InstanceSSO }) {
    const { locked } = sso;
    const saved = sso.stored || sso.configured;
    const form = useForm({
        issuer: sso.issuer,
        client_id: sso.client_id,
        client_secret: '',
        auto_provision: sso.auto_provision,
    });
    const hint = (setting: Setting, otherwise?: string) =>
        locked[setting] ? <SetBy variable={locked[setting]} /> : otherwise;
    return (
        <PageSection
            title="Provider"
            lead={
                <>
                    This instance's OpenID Connect provider. People sign in with it from the sign-in page.
                    {sso.read_only && (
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
                    if (form.processing || sso.read_only) return;
                    form.put('/admin/sso', {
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
                    <span className="text-meta text-mute">
                        {locked.redirect_uri ? (
                            <SetBy variable={locked.redirect_uri} />
                        ) : (
                            'Register this with the provider.'
                        )}
                    </span>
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
                <Switch
                    label="Create accounts"
                    hint={hint(
                        'auto_provision',
                        'Someone the provider signs in gets an account, if no account uses their verified email. Off, only existing accounts sign in.',
                    )}
                    disabled={!!locked.auto_provision}
                    checked={form.data.auto_provision}
                    onChange={(on) => form.setData('auto_provision', on)}
                />
                <div className="flex gap-2">
                    <Button
                        type="submit"
                        variant="primary"
                        disabled={sso.read_only || form.processing || (saved && !form.isDirty)}
                    >
                        {saved ? 'Save' : 'Add Provider'}
                    </Button>
                    {sso.stored && (
                        <Button variant="danger" onClick={() => router.delete('/admin/sso', { preserveScroll: true })}>
                            Remove Provider
                        </Button>
                    )}
                </div>
            </form>
        </PageSection>
    );
}
