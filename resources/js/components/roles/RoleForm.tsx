import { DynamicIcon } from '@/components/dynamic-icon';
import { groupPermissions } from '@/components/scripts/group-permission';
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
import {
    Form,
    FormControl,
    FormDescription,
    FormField,
    FormItem,
    FormLabel,
    FormMessage,
} from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from '@/components/ui/table';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { useTranslations } from '@/hooks/use-translations';
import {
    index as roleIndex,
    store as roleStore,
    update as roleUpdate,
} from '@/routes/role';
import { MenuItemForRole, Permission, Role } from '@/types/role';
import { zodResolver } from '@hookform/resolvers/zod';
import { router } from '@inertiajs/react';
import { ArrowLeft, Save, XCircle } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import * as z from 'zod';

const roleFormSchema = z.object({
    name: z
        .string()
        .min(1, 'Name is required')
        .max(255, 'Name must be 255 characters or less'),
    menuItems: z.array(z.number()).optional(),
    permissions: z.array(z.number()).optional(),
});

export type RoleFormData = z.infer<typeof roleFormSchema>;

interface RoleFormProps {
    role?: Role;
    menuItems: MenuItemForRole[];
    allPermissions: Permission[];
    errors?: Record<string, string | string[]>;
    mode: 'create' | 'edit';
}

/**
 * Group menu items by their grouping field.
 */
function groupMenuItems(
    menuItems: MenuItemForRole[],
): Map<string, MenuItemForRole[]> {
    const groups: Map<string, MenuItemForRole[]> = new Map();

    menuItems.forEach((item) => {
        const grouping = item.grouping || 'Other';
        if (!groups.has(grouping)) {
            groups.set(grouping, []);
        }
        groups.get(grouping)!.push(item);
    });

    return groups;
}

/**
 * Build hierarchical menu structure from flat list.
 */
function buildMenuTree(items: MenuItemForRole[]): MenuItemForRole[] {
    // Items are already ordered by lft from backend
    return items.filter((item) => item.parent_id === null);
}

/**
 * Get children of a menu item.
 */
function getChildren(
    items: MenuItemForRole[],
    parentId: number,
): MenuItemForRole[] {
    return items.filter((item) => item.parent_id === parentId);
}

export function RoleForm({
    role,
    menuItems,
    allPermissions,
    errors = {},
    mode,
}: RoleFormProps) {
    const { t } = useTranslations();
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [saveAndContinue, setSaveAndContinue] = useState(false);
    const processedErrorsRef = useRef<Record<string, string | string[]>>({});

    const isEditMode = mode === 'edit';

    const defaultValues: RoleFormData = {
        name: role?.name || '',
        menuItems: role?.menu_items?.map((m) => m.id) || [],
        permissions: role?.permissions?.map((p) => p.id as number) || [],
    };

    const form = useForm<RoleFormData>({
        resolver: zodResolver(roleFormSchema),
        defaultValues,
    });

    // Watch for form field changes using useWatch for React Compiler compatibility
    const watchedMenuItems = useWatch({
        control: form.control,
        name: 'menuItems',
    });
    const watchedPermissions = useWatch({
        control: form.control,
        name: 'permissions',
    });

    // Group permissions for the matrix
    const permissionGroups = useMemo(
        () => groupPermissions(allPermissions),
        [allPermissions],
    );

    // Group menu items by grouping
    const menuItemGroups = useMemo(
        () => groupMenuItems(menuItems),
        [menuItems],
    );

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
                !Object.keys(roleFormSchema.shape).includes(key)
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
                if (Object.keys(roleFormSchema.shape).includes(key)) {
                    form.setError(key as keyof RoleFormData, {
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
        values: RoleFormData,
        continueAdding: boolean = false,
    ) => {
        setIsSubmitting(true);
        processedErrorsRef.current = {};
        setSaveAndContinue(continueAdding);

        if (isEditMode && role) {
            router.put(roleUpdate.url(role.id as number), values, {
                onError: (serverErrors) => {
                    console.error('Error:', serverErrors);
                },
                onFinish: () => {
                    setIsSubmitting(false);
                },
            });
        } else {
            router.post(roleStore.url(), values, {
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

    /**
     * Render a menu item checkbox with its children recursively.
     */
    const renderMenuItem = (
        item: MenuItemForRole,
        allItems: MenuItemForRole[],
        level: number = 0,
    ) => {
        const children = getChildren(allItems, item.id);
        const currentMenuItems = watchedMenuItems || [];

        return (
            <div key={item.id} style={{ marginLeft: `${level * 1.25}rem` }}>
                <div className="flex items-center space-x-2 py-1">
                    <Checkbox
                        id={`menuitem-${item.id}`}
                        checked={currentMenuItems.includes(item.id)}
                        onCheckedChange={(checked) => {
                            const currentValue =
                                form.getValues('menuItems') || [];
                            if (checked) {
                                form.setValue('menuItems', [
                                    ...currentValue,
                                    item.id,
                                ]);
                            } else {
                                form.setValue(
                                    'menuItems',
                                    currentValue.filter((id) => id !== item.id),
                                );
                            }
                        }}
                    />
                    <label
                        htmlFor={`menuitem-${item.id}`}
                        className="flex cursor-pointer items-center gap-2 text-sm"
                    >
                        {item.icon && (
                            <DynamicIcon
                                name={item.icon}
                                className="h-4 w-4 text-muted-foreground"
                            />
                        )}
                        {item.name}
                    </label>
                </div>
                {children.length > 0 && (
                    <div>
                        {children.map((child) =>
                            renderMenuItem(child, allItems, level + 1),
                        )}
                    </div>
                )}
            </div>
        );
    };

    return (
        <Form {...form}>
            <form>
                <div className="space-y-6">
                    {/* General Errors */}
                    {generalErrors.length > 0 && (
                        <div className="space-y-2">
                            {generalErrors.map((error, index) => (
                                <Alert key={index} variant="destructive">
                                    <XCircle className="h-4 w-4" />
                                    <AlertDescription>{error}</AlertDescription>
                                </Alert>
                            ))}
                        </div>
                    )}

                    {/* Name Field */}
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                {t('admin.basic_information')}
                            </CardTitle>
                            <CardDescription>
                                {t('admin.enter_role_name')}
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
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
                                                placeholder={t(
                                                    'admin.name_placeholder_role',
                                                )}
                                                {...field}
                                            />
                                        </FormControl>
                                        <FormDescription>
                                            {t('admin.role_name_description')}
                                        </FormDescription>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                        </CardContent>
                    </Card>

                    {/* Tabs for Navigations and Permissions */}
                    <Tabs defaultValue="navigations" className="w-full">
                        <TabsList className="grid w-full grid-cols-2">
                            <TabsTrigger value="navigations">
                                {t('admin.navigations')}
                            </TabsTrigger>
                            <TabsTrigger value="permissions">
                                {t('admin.permissions')}
                            </TabsTrigger>
                        </TabsList>

                        {/* Navigations Tab */}
                        <TabsContent value="navigations">
                            <Card>
                                <CardHeader>
                                    <CardTitle>
                                        {t('admin.menu_access')}
                                    </CardTitle>
                                    <CardDescription>
                                        {t('admin.menu_access_description')}
                                    </CardDescription>
                                </CardHeader>
                                <CardContent>
                                    <div className="grid gap-6 md:grid-cols-2 lg:grid-cols-3">
                                        {Array.from(
                                            menuItemGroups.entries(),
                                        ).map(([grouping, items]) => (
                                            <Card
                                                key={grouping}
                                                className="border"
                                            >
                                                <CardHeader className="pb-3">
                                                    <CardTitle className="text-sm font-medium">
                                                        {grouping}
                                                    </CardTitle>
                                                </CardHeader>
                                                <CardContent className="space-y-1">
                                                    {buildMenuTree(items).map(
                                                        (item) =>
                                                            renderMenuItem(
                                                                item,
                                                                items,
                                                                0,
                                                            ),
                                                    )}
                                                </CardContent>
                                            </Card>
                                        ))}
                                    </div>
                                    {menuItems.length === 0 && (
                                        <p className="text-sm text-muted-foreground">
                                            {t('admin.no_menu_items_available')}
                                        </p>
                                    )}
                                </CardContent>
                            </Card>
                        </TabsContent>

                        {/* Permissions Tab */}
                        <TabsContent value="permissions">
                            <Card>
                                <CardHeader>
                                    <CardTitle>
                                        {t('admin.permissions')}
                                    </CardTitle>
                                    <CardDescription>
                                        {t(
                                            'admin.role_permissions_description',
                                        )}
                                    </CardDescription>
                                </CardHeader>
                                <CardContent>
                                    <div className="rounded-md border">
                                        <Table>
                                            <TableHeader>
                                                <TableRow>
                                                    <TableHead className="w-75">
                                                        {t('admin.permission')}
                                                    </TableHead>
                                                    <TableHead className="text-center">
                                                        {t('admin.view')}
                                                    </TableHead>
                                                    <TableHead className="text-center">
                                                        {t('admin.create')}
                                                    </TableHead>
                                                    <TableHead className="text-center">
                                                        {t('admin.update')}
                                                    </TableHead>
                                                    <TableHead className="text-center">
                                                        {t('admin.delete')}
                                                    </TableHead>
                                                </TableRow>
                                            </TableHeader>
                                            <TableBody>
                                                {permissionGroups.map(
                                                    (group) => {
                                                        const currentPermissions =
                                                            watchedPermissions ||
                                                            [];

                                                        // Get all available permission IDs for this group
                                                        const groupPermissionIds =
                                                            [
                                                                group.view?.id,
                                                                group.create
                                                                    ?.id,
                                                                group.update
                                                                    ?.id,
                                                                group.delete
                                                                    ?.id,
                                                            ].filter(
                                                                (
                                                                    id,
                                                                ): id is number =>
                                                                    id !==
                                                                    undefined,
                                                            );

                                                        // Check how many are selected
                                                        const selectedCount =
                                                            groupPermissionIds.filter(
                                                                (id) =>
                                                                    currentPermissions.includes(
                                                                        id,
                                                                    ),
                                                            ).length;

                                                        const allSelected =
                                                            groupPermissionIds.length >
                                                                0 &&
                                                            selectedCount ===
                                                                groupPermissionIds.length;
                                                        const someSelected =
                                                            selectedCount > 0 &&
                                                            selectedCount <
                                                                groupPermissionIds.length;

                                                        const togglePermission =
                                                            (
                                                                permission:
                                                                    | Permission
                                                                    | undefined,
                                                                checked: boolean,
                                                            ) => {
                                                                if (
                                                                    !permission?.id
                                                                )
                                                                    return;
                                                                const permId =
                                                                    permission.id as number;
                                                                const currentValue =
                                                                    form.getValues(
                                                                        'permissions',
                                                                    ) || [];
                                                                if (checked) {
                                                                    form.setValue(
                                                                        'permissions',
                                                                        [
                                                                            ...currentValue,
                                                                            permId,
                                                                        ],
                                                                    );
                                                                } else {
                                                                    form.setValue(
                                                                        'permissions',
                                                                        currentValue.filter(
                                                                            (
                                                                                id,
                                                                            ) =>
                                                                                id !==
                                                                                permId,
                                                                        ),
                                                                    );
                                                                }
                                                            };

                                                        const toggleAllInRow = (
                                                            checked: boolean,
                                                        ) => {
                                                            const currentValue =
                                                                form.getValues(
                                                                    'permissions',
                                                                ) || [];
                                                            if (checked) {
                                                                // Add all group permissions that aren't already selected
                                                                const newPermissions =
                                                                    [
                                                                        ...currentValue,
                                                                        ...groupPermissionIds.filter(
                                                                            (
                                                                                id,
                                                                            ) =>
                                                                                !currentValue.includes(
                                                                                    id,
                                                                                ),
                                                                        ),
                                                                    ];
                                                                form.setValue(
                                                                    'permissions',
                                                                    newPermissions,
                                                                );
                                                            } else {
                                                                // Remove all group permissions
                                                                form.setValue(
                                                                    'permissions',
                                                                    currentValue.filter(
                                                                        (id) =>
                                                                            !groupPermissionIds.includes(
                                                                                id,
                                                                            ),
                                                                    ),
                                                                );
                                                            }
                                                        };

                                                        return (
                                                            <TableRow
                                                                key={
                                                                    group.shortname
                                                                }
                                                            >
                                                                <TableCell className="font-medium">
                                                                    <div className="flex items-center gap-2">
                                                                        <Checkbox
                                                                            checked={
                                                                                allSelected
                                                                            }
                                                                            ref={(
                                                                                el,
                                                                            ) => {
                                                                                if (
                                                                                    el
                                                                                ) {
                                                                                    (
                                                                                        el as HTMLButtonElement & {
                                                                                            indeterminate: boolean;
                                                                                        }
                                                                                    ).indeterminate =
                                                                                        someSelected;
                                                                                }
                                                                            }}
                                                                            onCheckedChange={(
                                                                                checked,
                                                                            ) =>
                                                                                toggleAllInRow(
                                                                                    !!checked,
                                                                                )
                                                                            }
                                                                            aria-label={`Select all permissions for ${group.shortname}`}
                                                                        />
                                                                        {
                                                                            group.shortname
                                                                        }
                                                                    </div>
                                                                </TableCell>
                                                                <TableCell className="text-center">
                                                                    {group.view ? (
                                                                        <Checkbox
                                                                            checked={currentPermissions.includes(
                                                                                group
                                                                                    .view
                                                                                    .id as number,
                                                                            )}
                                                                            onCheckedChange={(
                                                                                checked,
                                                                            ) =>
                                                                                togglePermission(
                                                                                    group.view,
                                                                                    !!checked,
                                                                                )
                                                                            }
                                                                        />
                                                                    ) : (
                                                                        <span className="text-muted-foreground">
                                                                            -
                                                                        </span>
                                                                    )}
                                                                </TableCell>
                                                                <TableCell className="text-center">
                                                                    {group.create ? (
                                                                        <Checkbox
                                                                            checked={currentPermissions.includes(
                                                                                group
                                                                                    .create
                                                                                    .id as number,
                                                                            )}
                                                                            onCheckedChange={(
                                                                                checked,
                                                                            ) =>
                                                                                togglePermission(
                                                                                    group.create,
                                                                                    !!checked,
                                                                                )
                                                                            }
                                                                        />
                                                                    ) : (
                                                                        <span className="text-muted-foreground">
                                                                            -
                                                                        </span>
                                                                    )}
                                                                </TableCell>
                                                                <TableCell className="text-center">
                                                                    {group.update ? (
                                                                        <Checkbox
                                                                            checked={currentPermissions.includes(
                                                                                group
                                                                                    .update
                                                                                    .id as number,
                                                                            )}
                                                                            onCheckedChange={(
                                                                                checked,
                                                                            ) =>
                                                                                togglePermission(
                                                                                    group.update,
                                                                                    !!checked,
                                                                                )
                                                                            }
                                                                        />
                                                                    ) : (
                                                                        <span className="text-muted-foreground">
                                                                            -
                                                                        </span>
                                                                    )}
                                                                </TableCell>
                                                                <TableCell className="text-center">
                                                                    {group.delete ? (
                                                                        <Checkbox
                                                                            checked={currentPermissions.includes(
                                                                                group
                                                                                    .delete
                                                                                    .id as number,
                                                                            )}
                                                                            onCheckedChange={(
                                                                                checked,
                                                                            ) =>
                                                                                togglePermission(
                                                                                    group.delete,
                                                                                    !!checked,
                                                                                )
                                                                            }
                                                                        />
                                                                    ) : (
                                                                        <span className="text-muted-foreground">
                                                                            -
                                                                        </span>
                                                                    )}
                                                                </TableCell>
                                                            </TableRow>
                                                        );
                                                    },
                                                )}
                                            </TableBody>
                                        </Table>
                                    </div>
                                    {permissionGroups.length === 0 && (
                                        <p className="mt-4 text-sm text-muted-foreground">
                                            {t(
                                                'admin.no_permissions_available',
                                            )}
                                        </p>
                                    )}
                                </CardContent>
                            </Card>
                        </TabsContent>
                    </Tabs>

                    {/* Actions */}
                    <Card>
                        <CardContent className="flex flex-wrap gap-2 pt-6">
                            <Button
                                type="submit"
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
                                      ? t('admin.update_role_action')
                                      : t('admin.save_role')}
                            </Button>
                            {!isEditMode && (
                                <Button
                                    type="button"
                                    variant="outline"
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
                                onClick={() => router.visit(roleIndex.url())}
                            >
                                <ArrowLeft className="mr-2 h-4 w-4" />
                                {t('back_to_list')}
                            </Button>
                        </CardContent>
                    </Card>
                </div>
            </form>
        </Form>
    );
}
