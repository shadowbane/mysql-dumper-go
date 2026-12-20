import Heading from '@/components/heading';
import { DynamicField } from '@/components/settings/DynamicField';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card';
import AppLayout from '@/layouts/app-layout';
import { edit as settingEdit, index as settingsIndex, update as settingUpdate } from '@/routes/settings';
import { type BreadcrumbItem } from '@/types';
import { type SettingWithField } from '@/types/setting';
import { Head, Link, useForm } from '@inertiajs/react';
import { ArrowLeft, Loader2, Save } from 'lucide-react';
import { type FormEvent } from 'react';

interface EditSettingProps {
    setting: SettingWithField;
}

export default function SettingsEdit({ setting }: EditSettingProps) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Administration', href: settingsIndex.url() },
        { title: 'Settings', href: settingsIndex.url() },
        { title: setting.name, href: settingEdit.url(setting.id) },
    ];

    const { data, setData, put, processing, errors } = useForm({
        value: setting.value ?? '',
    });

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        put(settingUpdate.url(setting.id));
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Edit ${setting.name}`} />

            <div className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex items-center justify-between gap-4">
                    <Heading
                        title={setting.name}
                        description="Changes take effect immediately across all server, worker, and scheduler processes."
                    />
                    <Button variant="outline" size="sm" asChild>
                        <Link href={settingsIndex.url()}>
                            <ArrowLeft className="mr-1.5 h-4 w-4" />
                            Back
                        </Link>
                    </Button>
                </div>

                <form onSubmit={handleSubmit}>
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2 text-base">
                                <code className="rounded bg-muted px-2 py-0.5 text-xs font-normal">
                                    {setting.key}
                                </code>
                            </CardTitle>
                            {setting.description && (
                                <CardDescription>{setting.description}</CardDescription>
                            )}
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <DynamicField
                                field={setting.field_definition}
                                value={data.value}
                                onChange={(val) => setData('value', val)}
                                error={errors.value}
                                hasSecret={setting.has_secret}
                            />
                        </CardContent>
                        <CardFooter className="flex items-center justify-end gap-2 border-t pt-4">
                            <Button variant="outline" type="button" asChild>
                                <Link href={settingsIndex.url()}>Cancel</Link>
                            </Button>
                            <Button type="submit" disabled={processing}>
                                {processing ? (
                                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                                ) : (
                                    <Save className="mr-2 h-4 w-4" />
                                )}
                                Save Setting
                            </Button>
                        </CardFooter>
                    </Card>
                </form>
            </div>
        </AppLayout>
    );
}
