import { useForm } from '@inertiajs/react';
import { PageBody, PageSection } from '@/components/PageBody';
import { accountSection } from '@/components/shell/sections';
import { Button } from '@/components/ui/button';
import { Field, TextInput } from '@/components/ui/field';
import { toast } from '@/components/ui/toast';
import { AppShell } from '@/layouts/AppShell';

interface Props {
    account: { name: string; email: string };
}

export default function Profile({ account }: Props) {
    const form = useForm({ name: account.name, email: account.email });
    return (
        <AppShell section={accountSection}>
            <PageBody>
                <PageSection>
                    <form
                        className="flex md:max-w-sm flex-col gap-3"
                        onSubmit={(e) => {
                            e.preventDefault();
                            if (form.processing) return;
                            form.patch('/account', {
                                onSuccess: () => {
                                    form.setDefaults();
                                    toast.success('Profile saved');
                                },
                            });
                        }}
                    >
                        <Field label="Name" error={form.errors.name}>
                            <TextInput
                                autoComplete="name"
                                value={form.data.name}
                                onChange={(e) => form.setData('name', e.target.value)}
                            />
                        </Field>
                        <Field label="Email" error={form.errors.email}>
                            <TextInput
                                type="email"
                                autoComplete="email"
                                value={form.data.email}
                                onChange={(e) => form.setData('email', e.target.value)}
                            />
                        </Field>
                        <Button
                            type="submit"
                            variant="primary"
                            disabled={form.processing || !form.isDirty}
                            className="self-start"
                        >
                            Save
                        </Button>
                    </form>
                </PageSection>
            </PageBody>
        </AppShell>
    );
}
