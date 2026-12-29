import { Badge } from '@/components/ui/badge';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { ColumnConfig } from '@/components/ui/data-table/columns/types';
import { FilterProps } from '@/components/ui/data-table/filters/types';
import { useFlashMessages } from '@/hooks/use-flash-messages';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as auditLogsIndex } from '@/routes/audit-logs';
import {
    impersonate,
    create as userCreate,
    index as userIndex,
} from '@/routes/user';
import { type BreadcrumbItem, SharedData, User } from '@/types';
import { Permissions } from '@/types/page-permission';
import { type PaginatedResponse } from '@/types/paginated-response';
import { RoleOption } from '@/types/role';
import { Head, router, usePage } from '@inertiajs/react';
import { formatDistanceToNow } from 'date-fns';
import { ScrollText, VenetianMask } from 'lucide-react';

interface Props extends SharedData {
    users: PaginatedResponse<User>;
    allRoles: RoleOption[];
    permissions: Permissions;
}

const columnConfigs: ColumnConfig[] = [
    {
        type: 'text',
        name: 'name',
        label: 'Name',
    },
    {
        type: 'text',
        name: 'email',
        label: 'Email',
    },
    {
        type: 'custom',
        name: 'roles',
        label: 'Roles',
        sortable: false,
        transform: (_value, row) => {
            const roles = row.roles || [];
            if (roles.length === 0) {
                return <span className="text-muted-foreground">No roles</span>;
            }
            return (
                <div className="flex flex-wrap gap-1">
                    {roles.map((role: { id: number; name: string }) => (
                        <Badge key={role.id} variant="secondary">
                            {role.name}
                        </Badge>
                    ))}
                </div>
            );
        },
    },
    {
        type: 'custom',
        name: 'last_login_at',
        label: 'Last Login',
        sortable: true,
        hideOnMobile: true,
        transform: (value) => {
            if (!value || typeof value !== 'string') {
                return <span className="text-xs text-muted-foreground">Never</span>;
            }
            const date = new Date(value);
            return (
                <span className="text-xs text-muted-foreground" title={date.toLocaleString()}>
                    {formatDistanceToNow(date, { addSuffix: true })}
                </span>
            );
        },
    },
    {
        type: 'custom',
        name: 'last_active_at',
        label: 'Last Active',
        sortable: true,
        hideOnMobile: true,
        transform: (value) => {
            if (!value || typeof value !== 'string') {
                return <span className="text-xs text-muted-foreground">Never</span>;
            }
            const date = new Date(value);
            return (
                <span className="text-xs text-muted-foreground" title={date.toLocaleString()}>
                    {formatDistanceToNow(date, { addSuffix: true })}
                </span>
            );
        },
    },
];

export default function UsersIndex({ users, allRoles, permissions }: Props) {
    useFlashMessages();
    const { t } = useTranslations();
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('sidebar.users'), href: userIndex.url() },
    ];

    const { auth, canImpersonate } = usePage<SharedData>().props;
    const columns = createDynamicColumns<User>(columnConfigs);

    const filters: FilterProps[] = [
        {
            type: 'select',
            identifier: 'role',
            label: 'Role',
            options: allRoles.map((role) => ({
                value: role.id.toString(),
                label: role.name,
            })),
            multiple: true,
        },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={t('sidebar.users')} />
            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable
                    pageTitle={t('sidebar.users')}
                    pageSubtitle={t('admin.manage_user_accounts')}
                    columns={columns}
                    data={users}
                    onlyProps={['users']}
                    enableSearch={true}
                    searchPlaceholder={t('admin.search_users')}
                    filters={filters}
                    actions={{
                        create: permissions.create
                            ? {
                                  type: 'route',
                                  label: t('admin.create_user'),
                                  action: userCreate.url(),
                              }
                            : undefined,
                        edit: {
                            enabled: permissions.update,
                            baseUrl: userIndex.url(),
                        },
                        delete: {
                            enabled: permissions.delete,
                            baseUrl: userIndex.url(),
                            name: 'user',
                            value: 'name',
                        },
                        additionalActions: [
                            {
                                type: 'command',
                                label: 'Audit Logs',
                                icon: <ScrollText className="h-4 w-4" />,
                                action: (row: User) => {
                                    router.visit(
                                        auditLogsIndex.url({ query: { user: row.id } }),
                                    );
                                },
                                placement: 'inline',
                                order: 'beginning',
                            },
                            ...(canImpersonate
                                ? [
                                      {
                                          type: 'command' as const,
                                          label: 'Impersonate',
                                          icon: <VenetianMask className="h-4 w-4" />,
                                          action: (row: User) => {
                                              router.post(
                                                  impersonate.url({ user: row.id }),
                                              );
                                          },
                                          disabled: (row: User) => {
                                              return row.id === auth.user.id;
                                          },
                                          placement: 'inline' as const,
                                          order: 'beginning' as const,
                                      },
                                  ]
                                : []),
                        ],
                    }}
                />
            </div>
        </AppLayout>
    );
}
