import { Alert, AlertDescription } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Combobox } from '@/components/ui/combobox';
import {
    Form,
    FormControl,
    FormDescription,
    FormField,
    FormItem,
    FormLabel,
    FormMessage,
} from '@/components/ui/form';
import { IconPicker, type IconName } from '@/components/ui/icon-picker';
import { Input } from '@/components/ui/input';
import { useTranslations } from '@/hooks/use-translations';
import {
    index as menuItemIndex,
    store as menuItemStore,
    update as menuItemUpdate,
} from '@/routes/menu-item';
import { MenuItem, ParentOption, Role } from '@/types/menu-item';
import { zodResolver } from '@hookform/resolvers/zod';
import { router } from '@inertiajs/react';
import { ArrowLeft, Save, XCircle } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import * as z from 'zod';

const menuItemFormSchema = z.object({
    name: z
        .string()
        .min(1, 'Label is required')
        .max(100, 'Label must be 100 characters or less'),
    grouping: z
        .string()
        .max(100, 'Grouping must be 100 characters or less')
        .optional()
        .nullable(),
    link: z
        .string()
        .max(255, 'URL must be 255 characters or less')
        .optional()
        .nullable(),
    parent_id: z.string().optional().nullable(),
    icon: z
        .string()
        .max(100, 'Icon must be 100 characters or less')
        .optional()
        .nullable(),
    roles: z.array(z.number()).optional(),
});

export type MenuItemFormData = z.infer<typeof menuItemFormSchema>;

interface MenuItemFormProps {
    menuItem?: MenuItem;
    parents: ParentOption[];
    roles: Role[];
    errors?: Record<string, string | string[]>;
    mode: 'create' | 'edit';
}

export function MenuItemForm({
    menuItem,
    parents,
    roles,
    errors = {},
    mode,
}: MenuItemFormProps) {
    const { t } = useTranslations();
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [saveAndContinue, setSaveAndContinue] = useState(false);
    const processedErrorsRef = useRef<Record<string, string | string[]>>({});

    const isEditMode = mode === 'edit';

    const defaultValues: MenuItemFormData = {
        name: menuItem?.name || '',
        grouping: menuItem?.grouping || '',
        link: menuItem?.link || '',
        parent_id: menuItem?.parent_id?.toString() || '',
        icon: menuItem?.icon || '',
        roles: (menuItem?.roles?.map((r) => r.id) as number[]) || [],
    };

    const form = useForm<MenuItemFormData>({
        resolver: zodResolver(menuItemFormSchema),
        defaultValues,
    });

    // Derive general errors from props
    const generalErrors = useMemo(() => {
        if (isSubmitting || !errors || Object.keys(errors).length === 0) {
            return [];
        }
        const formErrors: string[] = [];
        for (const [key, value] of Object.entries(errors)) {
            const errorMessage = Array.isArray(value) ? value[0] : value;
            if (
                !isNaN(Number(key)) ||
                !Object.keys(menuItemFormSchema.shape).includes(key)
            ) {
                formErrors.push(errorMessage || '');
            }
        }
        return formErrors;
    }, [errors, isSubmitting]);

    // Set field-specific errors from backend (side effect for syncing with form state)
    useEffect(() => {
        if (errors && Object.keys(errors).length > 0) {
            // Only process if errors changed
            if (
                JSON.stringify(errors) ===
                JSON.stringify(processedErrorsRef.current)
            ) {
                return;
            }
            processedErrorsRef.current = errors;

            for (const [key, value] of Object.entries(errors)) {
                const errorMessage = Array.isArray(value) ? value[0] : value;
                if (Object.keys(menuItemFormSchema.shape).includes(key)) {
                    form.setError(key as keyof MenuItemFormData, {
                        type: 'server',
                        message: errorMessage,
                    });
                }
            }
        }
    }, [errors, form]);

    const resetForm = () => {
        form.reset(defaultValues);
        processedErrorsRef.current = {};
    };

    const onSubmitHandler = (
        values: MenuItemFormData,
        continueAdding: boolean = false,
    ) => {
        setIsSubmitting(true);
        processedErrorsRef.current = {};
        setSaveAndContinue(continueAdding);

        if (isEditMode && menuItem) {
            router.put(menuItemUpdate.url(menuItem.id as number), values, {
                onError: (serverErrors) => {
                    console.error('Error:', serverErrors);
                },
                onFinish: () => {
                    setIsSubmitting(false);
                },
            });
        } else {
            router.post(menuItemStore.url(), values, {
                onSuccess: () => {
                    if (continueAdding) {
                        resetForm();
                    }
                },
                onError: (serverErrors) => {
                    console.error('Error:', serverErrors);
                },
                onFinish: () => {
                    setIsSubmitting(false);
                },
            });
        }
    };

    return (
        <Form {...form}>
            <form>
                <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                    {/* Main Form */}
                    <div className="space-y-6 lg:col-span-2">
                        {/* General Errors */}
                        {generalErrors.length > 0 && (
                            <div className="space-y-2">
                                {generalErrors.map((error, index) => (
                                    <Alert key={index} variant="destructive">
                                        <XCircle className="h-4 w-4" />
                                        <AlertDescription>
                                            {error}
                                        </AlertDescription>
                                    </Alert>
                                ))}
                            </div>
                        )}

                        {/* Basic Information */}
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    {t('admin.basic_information')}
                                </CardTitle>
                                <CardDescription>
                                    {t('admin.menu_label_grouping')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-4">
                                <FormField
                                    control={form.control}
                                    name="name"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>
                                                {t('admin.name')}{' '}
                                                <span className="text-red-500">
                                                    *
                                                </span>
                                            </FormLabel>
                                            <FormControl>
                                                <Input
                                                    placeholder={t('dashboard')}
                                                    {...field}
                                                />
                                            </FormControl>
                                            <FormDescription>
                                                {t(
                                                    'admin.sidebar_display_text',
                                                )}
                                            </FormDescription>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />

                                <FormField
                                    control={form.control}
                                    name="grouping"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>
                                                {t('admin.grouping')}
                                            </FormLabel>
                                            <FormControl>
                                                <Input
                                                    placeholder={t(
                                                        'admin.admin',
                                                    )}
                                                    {...field}
                                                    value={field.value ?? ''}
                                                />
                                            </FormControl>
                                            <FormDescription>
                                                {t('admin.optional_grouping')}
                                            </FormDescription>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            </CardContent>
                        </Card>

                        {/* Navigation */}
                        <Card>
                            <CardHeader>
                                <CardTitle>{t('admin.navigation')}</CardTitle>
                                <CardDescription>
                                    {t('admin.url_parent_description')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-4">
                                <FormField
                                    control={form.control}
                                    name="link"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>
                                                {t('admin.url')}
                                            </FormLabel>
                                            <FormControl>
                                                <Input
                                                    placeholder="/dashboard"
                                                    {...field}
                                                    value={field.value ?? ''}
                                                />
                                            </FormControl>
                                            <FormDescription>
                                                {t('admin.menu_link_path')}
                                            </FormDescription>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />

                                <FormField
                                    control={form.control}
                                    name="parent_id"
                                    render={({ field }) => {
                                        const selectedParent = field.value
                                            ? (parents.find(
                                                  (p) =>
                                                      p.id.toString() ===
                                                      field.value,
                                              ) ?? null)
                                            : null;

                                        return (
                                            <FormItem>
                                                <FormLabel>
                                                    {t(
                                                        'admin.parent_menu_item',
                                                    )}
                                                </FormLabel>
                                                <FormControl>
                                                    <Combobox
                                                        options={parents}
                                                        value={selectedParent}
                                                        onChange={(value) => {
                                                            const parent =
                                                                value as ParentOption | null;
                                                            field.onChange(
                                                                parent?.id?.toString() ??
                                                                    '',
                                                            );
                                                        }}
                                                        placeholder={t(
                                                            'admin.no_parent',
                                                        )}
                                                        searchPlaceholder={t(
                                                            'admin.search_parents',
                                                        )}
                                                        emptyText={t(
                                                            'admin.no_parents',
                                                        )}
                                                        allowClear
                                                    />
                                                </FormControl>
                                                <FormDescription>
                                                    {t('admin.make_child_menu')}
                                                </FormDescription>
                                                <FormMessage />
                                            </FormItem>
                                        );
                                    }}
                                />
                            </CardContent>
                        </Card>

                        {/* Role Restrictions */}
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    {t('admin.role_restrictions')}
                                </CardTitle>
                                <CardDescription>
                                    {t('admin.select_visible_roles')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                <FormField
                                    control={form.control}
                                    name="roles"
                                    render={() => (
                                        <FormItem>
                                            <div className="grid grid-cols-2 gap-4 md:grid-cols-3">
                                                {roles.map((role) => (
                                                    <FormField
                                                        key={role.id}
                                                        control={form.control}
                                                        name="roles"
                                                        render={({ field }) => (
                                                            <FormItem
                                                                key={role.id}
                                                                className="flex flex-row items-start space-y-0 space-x-3"
                                                            >
                                                                <FormControl>
                                                                    <Checkbox
                                                                        checked={field.value?.includes(
                                                                            role.id as number,
                                                                        )}
                                                                        onCheckedChange={(
                                                                            checked,
                                                                        ) => {
                                                                            const currentValue =
                                                                                field.value ||
                                                                                [];
                                                                            if (
                                                                                checked
                                                                            ) {
                                                                                field.onChange(
                                                                                    [
                                                                                        ...currentValue,
                                                                                        role.id,
                                                                                    ],
                                                                                );
                                                                            } else {
                                                                                field.onChange(
                                                                                    currentValue.filter(
                                                                                        (
                                                                                            value,
                                                                                        ) =>
                                                                                            value !==
                                                                                            role.id,
                                                                                    ),
                                                                                );
                                                                            }
                                                                        }}
                                                                    />
                                                                </FormControl>
                                                                <FormLabel className="cursor-pointer font-normal">
                                                                    {role.name}
                                                                </FormLabel>
                                                            </FormItem>
                                                        )}
                                                    />
                                                ))}
                                            </div>
                                            {roles.length === 0 && (
                                                <p className="text-sm text-muted-foreground">
                                                    {t(
                                                        'admin.no_roles_for_menu',
                                                    )}
                                                </p>
                                            )}
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            </CardContent>
                        </Card>
                    </div>

                    {/* Sidebar */}
                    <div className="space-y-6">
                        {/* Icon */}
                        <Card>
                            <CardHeader>
                                <CardTitle>{t('admin.icon')}</CardTitle>
                                <CardDescription>
                                    {t('admin.choose_icon')}
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                <FormField
                                    control={form.control}
                                    name="icon"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormControl>
                                                <IconPicker
                                                    value={
                                                        field.value as
                                                            IconName | undefined
                                                    }
                                                    onValueChange={(name) =>
                                                        field.onChange(
                                                            name ?? '',
                                                        )
                                                    }
                                                    triggerPlaceholder={t(
                                                        'admin.select_icon',
                                                    )}
                                                    allowClear
                                                />
                                            </FormControl>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            </CardContent>
                        </Card>

                        {/* Actions */}
                        <Card>
                            <CardContent className="space-y-2 pt-6">
                                <Button
                                    type="submit"
                                    className="w-full"
                                    disabled={isSubmitting}
                                    onClick={(e: React.FormEvent) => {
                                        e.preventDefault();
                                        form.handleSubmit((values) =>
                                            onSubmitHandler(values, false),
                                        )();
                                    }}
                                >
                                    <Save className="mr-2 h-4 w-4" />
                                    {isSubmitting && !saveAndContinue
                                        ? t('saving')
                                        : isEditMode
                                          ? t('admin.update_menu_item_action')
                                          : t('admin.save_menu_item')}
                                </Button>
                                {!isEditMode && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        className="w-full"
                                        disabled={isSubmitting}
                                        onClick={(e: React.FormEvent) => {
                                            e.preventDefault();
                                            form.handleSubmit((values) =>
                                                onSubmitHandler(values, true),
                                            )();
                                        }}
                                    >
                                        {isSubmitting && saveAndContinue
                                            ? t('saving')
                                            : t('admin.save_add_another')}
                                    </Button>
                                )}
                                <Button
                                    type="button"
                                    variant="ghost"
                                    className="w-full"
                                    onClick={() =>
                                        router.visit(menuItemIndex.url())
                                    }
                                >
                                    <ArrowLeft className="mr-2 h-4 w-4" />
                                    {t('back_to_list')}
                                </Button>
                            </CardContent>
                        </Card>
                    </div>
                </div>
            </form>
        </Form>
    );
}
