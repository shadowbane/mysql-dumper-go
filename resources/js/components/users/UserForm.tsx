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
import { useTranslations } from '@/hooks/use-translations';
import {
    index as userIndex,
    store as userStore,
    update as userUpdate,
} from '@/routes/user';
import { User } from '@/types';
import { Permission, RoleOption } from '@/types/role';
import { zodResolver } from '@hookform/resolvers/zod';
import { router } from '@inertiajs/react';
import { ArrowLeft, Save, XCircle } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import * as z from 'zod';

// Schema for create mode (email and password required)
const createUserFormSchema = z
    .object({
        name: z
            .string()
            .min(1, 'Name is required')
            .max(255, 'Name must be 255 characters or less'),
        email: z
            .email('Invalid email address')
            .max(255, 'Email must be 255 characters or less'),
        password: z.string().min(8, 'Password must be at least 8 characters'),
        password_confirmation: z
            .string()
            .min(1, 'Password confirmation is required'),
        roles: z.array(z.number()).optional(),
        permissions: z.array(z.number()).optional(),
    })
    .refine((data) => data.password === data.password_confirmation, {
        message: "Passwords don't match",
        path: ['password_confirmation'],
    });

// Schema for edit mode (password optional)
const editUserFormSchema = z
    .object({
        name: z
            .string()
            .min(1, 'Name is required')
            .max(255, 'Name must be 255 characters or less'),
        password: z
            .string()
            .min(8, 'Password must be at least 8 characters')
            .optional()
            .or(z.literal('')),
        password_confirmation: z.string().optional().or(z.literal('')),
        roles: z.array(z.number()).optional(),
        permissions: z.array(z.number()).optional(),
    })
    .refine(
        (data) => {
            if (data.password && data.password.length > 0) {
                return data.password === data.password_confirmation;
            }
            return true;
        },
        {
            message: "Passwords don't match",
            path: ['password_confirmation'],
        },
    );

export type CreateUserFormData = z.infer<typeof createUserFormSchema>;
export type EditUserFormData = z.infer<typeof editUserFormSchema>;
export type UserFormData = CreateUserFormData | EditUserFormData;

interface UserFormProps {
    user?: User;
    allRoles: RoleOption[];
    allPermissions: Permission[];
    errors?: Record<string, string | string[]>;
    mode: 'create' | 'edit';
}

/**
 * Get all permission IDs that are inherited from selected roles.
 */
function getInheritedPermissionIds(
    selectedRoleIds: number[],
    allRoles: RoleOption[],
): Set<number> {
    const inherited = new Set<number>();
    selectedRoleIds.forEach((roleId) => {
        const role = allRoles.find((r) => r.id === roleId);
        if (role) {
            role.permission_ids.forEach((permId) => inherited.add(permId));
        }
    });
    return inherited;
}

// use custom keys for schema, as we have separate formSchemas
const SCHEMA_KEYS = [
    'name',
    'email',
    'password',
    'password_confirmation',
    'roles',
    'permissions',
] as const;

export function UserForm({
    user,
    allRoles,
    allPermissions,
    errors = {},
    mode,
}: UserFormProps) {
    const { t } = useTranslations();
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [saveAndContinue, setSaveAndContinue] = useState(false);
    const processedErrorsRef = useRef<Record<string, string | string[]>>({});

    const isEditMode = mode === 'edit';

    const defaultValues = isEditMode
        ? {
              name: user?.name || '',
              password: '',
              password_confirmation: '',
              roles: user?.roles?.map((r) => r.id as number) || [],
              permissions: user?.permissions?.map((p) => p.id as number) || [],
          }
        : {
              name: '',
              email: '',
              password: '',
              password_confirmation: '',
              roles: [] as number[],
              permissions: [] as number[],
          };

    const form = useForm<UserFormData>({
        resolver: zodResolver(
            isEditMode ? editUserFormSchema : createUserFormSchema,
        ),
        defaultValues,
    });

    // Watch for role and permission changes using useWatch for React Compiler compatibility
    const watchedRoles = useWatch({ control: form.control, name: 'roles' });
    const watchedPermissions = useWatch({
        control: form.control,
        name: 'permissions',
    });
    const inheritedPermissionIds = useMemo(
        () => getInheritedPermissionIds(watchedRoles || [], allRoles),
        [watchedRoles, allRoles],
    );

    // Group permissions for the matrix
    const permissionGroups = useMemo(
        () => groupPermissions(allPermissions),
        [allPermissions],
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
                !SCHEMA_KEYS.includes(key as (typeof SCHEMA_KEYS)[number])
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
                if (SCHEMA_KEYS.includes(key as (typeof SCHEMA_KEYS)[number])) {
                    form.setError(key as keyof UserFormData, {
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
        values: UserFormData,
        continueAdding: boolean = false,
    ) => {
        setIsSubmitting(true);
        processedErrorsRef.current = {};
        setSaveAndContinue(continueAdding);

        // Filter out permissions that are already inherited from roles
        // Only send direct permissions that aren't covered by roles
        const directPermissions = (values.permissions || []).filter(
            (permId) => !inheritedPermissionIds.has(permId),
        );

        const submitData = {
            ...values,
            permissions: directPermissions,
        };

        if (isEditMode && user) {
            router.put(userUpdate.url(user.id as string), submitData, {
                onError: (serverErrors) => {
                    console.error('Error:', serverErrors);
                },
                onFinish: () => {
                    setIsSubmitting(false);
                },
            });
        } else {
            router.post(userStore.url(), submitData, {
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

                    {/* Basic Information Section */}
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('admin.user_information')}</CardTitle>
                            <CardDescription>
                                {isEditMode
                                    ? t('admin.update_user_details')
                                    : t('admin.enter_user_details')}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            {/* Name Field */}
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
                                                placeholder="John Doe"
                                                autoComplete="name"
                                                {...field}
                                            />
                                        </FormControl>
                                        <FormDescription>
                                            {t('admin.full_name_user')}
                                        </FormDescription>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />

                            {/* Email Field (only in create mode) */}
                            {!isEditMode ? (
                                <FormField
                                    control={form.control}
                                    name="email"
                                    render={({ field }) => (
                                        <FormItem>
                                            <FormLabel>
                                                {t('admin.email')}{' '}
                                                <span className="text-red-500">
                                                    *
                                                </span>
                                            </FormLabel>
                                            <FormControl>
                                                <Input
                                                    type="email"
                                                    placeholder="john@example.com"
                                                    autoComplete="email"
                                                    {...field}
                                                />
                                            </FormControl>
                                            <FormDescription>
                                                {t('admin.email_for_login')}
                                            </FormDescription>
                                            <FormMessage />
                                        </FormItem>
                                    )}
                                />
                            ) : (
                                <div className="space-y-2">
                                    <FormLabel>{t('admin.email')}</FormLabel>
                                    <Input
                                        type="email"
                                        value={user?.email || ''}
                                        disabled
                                        className="bg-muted"
                                        autoComplete="off"
                                    />
                                    <p className="text-sm text-muted-foreground">
                                        {t('admin.email_cannot_change')}
                                    </p>
                                </div>
                            )}

                            {/* Password Field */}
                            <FormField
                                control={form.control}
                                name="password"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>
                                            {t('admin.password')}{' '}
                                            {!isEditMode && (
                                                <span className="text-red-500">
                                                    *
                                                </span>
                                            )}
                                        </FormLabel>
                                        <FormControl>
                                            <Input
                                                type="password"
                                                placeholder={
                                                    isEditMode
                                                        ? t(
                                                              'admin.leave_password_empty',
                                                          )
                                                        : t(
                                                              'admin.enter_password',
                                                          )
                                                }
                                                autoComplete={
                                                    isEditMode
                                                        ? 'new-password'
                                                        : 'new-password'
                                                }
                                                {...field}
                                            />
                                        </FormControl>
                                        <FormDescription>
                                            {isEditMode
                                                ? t(
                                                      'admin.keep_current_password',
                                                  )
                                                : t('admin.minimum_password')}
                                        </FormDescription>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />

                            {/* Password Confirmation Field */}
                            <FormField
                                control={form.control}
                                name="password_confirmation"
                                render={({ field }) => (
                                    <FormItem>
                                        <FormLabel>
                                            {t('admin.confirm_password')}{' '}
                                            {!isEditMode && (
                                                <span className="text-red-500">
                                                    *
                                                </span>
                                            )}
                                        </FormLabel>
                                        <FormControl>
                                            <Input
                                                type="password"
                                                placeholder={t(
                                                    'admin.confirm_password',
                                                )}
                                                autoComplete="new-password"
                                                {...field}
                                            />
                                        </FormControl>
                                        <FormMessage />
                                    </FormItem>
                                )}
                            />
                        </CardContent>
                    </Card>

                    {/* Roles Section */}
                    <Card>
                        <CardHeader>
                            <CardTitle>{t('admin.roles')}</CardTitle>
                            <CardDescription>
                                {t('admin.select_user_roles')}
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
                                {allRoles.map((role) => (
                                    <div
                                        key={role.id}
                                        className="flex items-center space-x-2"
                                    >
                                        <Checkbox
                                            id={`role-${role.id}`}
                                            checked={(
                                                watchedRoles || []
                                            ).includes(role.id)}
                                            onCheckedChange={(checked) => {
                                                const currentValue =
                                                    form.getValues('roles') ||
                                                    [];
                                                if (checked) {
                                                    form.setValue('roles', [
                                                        ...currentValue,
                                                        role.id,
                                                    ]);
                                                } else {
                                                    form.setValue(
                                                        'roles',
                                                        currentValue.filter(
                                                            (id) =>
                                                                id !== role.id,
                                                        ),
                                                    );
                                                }
                                            }}
                                        />
                                        <label
                                            htmlFor={`role-${role.id}`}
                                            className="cursor-pointer text-sm leading-none font-medium peer-disabled:cursor-not-allowed peer-disabled:opacity-70"
                                        >
                                            {role.name}
                                            {role.permission_ids.length > 0 && (
                                                <span className="ml-1 text-xs text-muted-foreground">
                                                    (
                                                    {role.permission_ids.length}{' '}
                                                    permissions)
                                                </span>
                                            )}
                                        </label>
                                    </div>
                                ))}
                            </div>
                            {allRoles.length === 0 && (
                                <p className="text-sm text-muted-foreground">
                                    {t('admin.no_roles_available')}
                                </p>
                            )}
                        </CardContent>
                    </Card>

                    {/* Permissions Section */}
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                {t('admin.additional_permissions')}
                            </CardTitle>
                            <CardDescription>
                                {t('admin.grant_additional_permissions')}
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
                                        {permissionGroups.map((group) => {
                                            const currentPermissions =
                                                watchedPermissions || [];

                                            // Get all available permission IDs for this group
                                            const groupPermissionIds = [
                                                group.view?.id,
                                                group.create?.id,
                                                group.update?.id,
                                                group.delete?.id,
                                            ].filter(
                                                (id): id is number =>
                                                    id !== undefined,
                                            );

                                            // Check how many are selected (including inherited)
                                            const selectedCount =
                                                groupPermissionIds.filter(
                                                    (id) =>
                                                        currentPermissions.includes(
                                                            id,
                                                        ) ||
                                                        inheritedPermissionIds.has(
                                                            id,
                                                        ),
                                                ).length;

                                            const allSelected =
                                                groupPermissionIds.length > 0 &&
                                                selectedCount ===
                                                    groupPermissionIds.length;
                                            const someSelected =
                                                selectedCount > 0 &&
                                                selectedCount <
                                                    groupPermissionIds.length;

                                            const togglePermission = (
                                                permission:
                                                    Permission | undefined,
                                                checked: boolean,
                                            ) => {
                                                if (!permission?.id) return;
                                                const permId =
                                                    permission.id as number;
                                                // Don't allow toggling inherited permissions
                                                if (
                                                    inheritedPermissionIds.has(
                                                        permId,
                                                    )
                                                )
                                                    return;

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
                                                            (id) =>
                                                                id !== permId,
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
                                                // Filter out inherited permissions
                                                const toggleableIds =
                                                    groupPermissionIds.filter(
                                                        (id) =>
                                                            !inheritedPermissionIds.has(
                                                                id,
                                                            ),
                                                    );

                                                if (checked) {
                                                    // Add all group permissions that aren't already selected or inherited
                                                    const newPermissions = [
                                                        ...currentValue,
                                                        ...toggleableIds.filter(
                                                            (id) =>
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
                                                    // Remove all non-inherited group permissions
                                                    form.setValue(
                                                        'permissions',
                                                        currentValue.filter(
                                                            (id) =>
                                                                !toggleableIds.includes(
                                                                    id,
                                                                ),
                                                        ),
                                                    );
                                                }
                                            };

                                            const renderPermissionCell = (
                                                permission:
                                                    Permission | undefined,
                                            ) => {
                                                if (!permission) {
                                                    return (
                                                        <span className="text-muted-foreground">
                                                            -
                                                        </span>
                                                    );
                                                }

                                                const permId =
                                                    permission.id as number;
                                                const isInherited =
                                                    inheritedPermissionIds.has(
                                                        permId,
                                                    );
                                                const isDirectlyAssigned =
                                                    currentPermissions.includes(
                                                        permId,
                                                    );
                                                const isChecked =
                                                    isInherited ||
                                                    isDirectlyAssigned;

                                                return (
                                                    <div className="flex flex-col items-center">
                                                        <Checkbox
                                                            checked={isChecked}
                                                            disabled={
                                                                isInherited
                                                            }
                                                            onCheckedChange={(
                                                                checked,
                                                            ) =>
                                                                togglePermission(
                                                                    permission,
                                                                    !!checked,
                                                                )
                                                            }
                                                            className={
                                                                isInherited
                                                                    ? 'opacity-60'
                                                                    : ''
                                                            }
                                                        />
                                                        {isInherited && (
                                                            <span className="mt-0.5 text-[10px] text-muted-foreground">
                                                                role
                                                            </span>
                                                        )}
                                                    </div>
                                                );
                                            };

                                            return (
                                                <TableRow key={group.shortname}>
                                                    <TableCell className="font-medium">
                                                        <div className="flex items-center gap-2">
                                                            <Checkbox
                                                                checked={
                                                                    allSelected
                                                                }
                                                                ref={(el) => {
                                                                    if (el) {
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
                                                            {group.shortname}
                                                        </div>
                                                    </TableCell>
                                                    <TableCell className="text-center">
                                                        {renderPermissionCell(
                                                            group.view,
                                                        )}
                                                    </TableCell>
                                                    <TableCell className="text-center">
                                                        {renderPermissionCell(
                                                            group.create,
                                                        )}
                                                    </TableCell>
                                                    <TableCell className="text-center">
                                                        {renderPermissionCell(
                                                            group.update,
                                                        )}
                                                    </TableCell>
                                                    <TableCell className="text-center">
                                                        {renderPermissionCell(
                                                            group.delete,
                                                        )}
                                                    </TableCell>
                                                </TableRow>
                                            );
                                        })}
                                    </TableBody>
                                </Table>
                            </div>
                            {permissionGroups.length === 0 && (
                                <p className="mt-4 text-sm text-muted-foreground">
                                    {t('admin.no_permissions_available')}
                                </p>
                            )}
                        </CardContent>
                    </Card>

                    {/* Actions */}
                    <Card>
                        <CardContent className="flex flex-wrap gap-2 pt-6">
                            <Button
                                type="button"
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
                                      ? t('admin.update_user_action')
                                      : t('admin.save_user')}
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
                                onClick={() => router.visit(userIndex.url())}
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
