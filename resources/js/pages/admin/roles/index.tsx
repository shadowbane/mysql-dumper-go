import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { ColumnConfig } from '@/components/ui/data-table/columns/types';
import { useFlashMessages } from '@/hooks/use-flash-messages';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { create as roleCreate, index as roleIndex } from '@/routes/role';
import { type BreadcrumbItem, SharedData } from '@/types';
import { Permissions } from '@/types/page-permission';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Role } from '@/types/role';
import { Head } from '@inertiajs/react';

interface Props extends SharedData {
    roles: PaginatedResponse<Role>;
    permissions: Permissions;
}

const columnConfigs: ColumnConfig[] = [
    {
        type: 'text',
        name: 'name',
        label: 'Name',
    },
    {
        type: 'custom',
        name: 'users_count',
        label: 'Users',
        sortable: false,
        transform: (_value, row) => {
            const count = row.users_count ?? 0;
            return `${count} user${count !== 1 ? 's' : ''}`;
        },
    },
];

export default function RolesIndex({ roles, permissions }: Props) {
    useFlashMessages();
    const { t } = useTranslations();
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('sidebar.roles'), href: roleIndex.url() },
    ];

    const columns = createDynamicColumns<Role>(columnConfigs);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={t('sidebar.roles')} />
            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable
                    pageTitle={t('sidebar.roles')}
                    pageSubtitle={t('admin.manage_user_roles')}
                    columns={columns}
                    data={roles}
                    onlyProps={['roles']}
                    enableSearch={true}
                    searchPlaceholder={t('admin.search_roles')}
                    actions={{
                        create: permissions.create
                            ? {
                                  type: 'route',
                                  label: t('admin.add_role'),
                                  action: roleCreate.url(),
                              }
                            : undefined,
                        edit: {
                            enabled: permissions.update,
                            baseUrl: roleIndex.url(),
                        },
                        delete: {
                            enabled: permissions.delete,
                            baseUrl: roleIndex.url(),
                            name: 'role',
                            value: 'name',
                        },
                    }}
                />
            </div>
        </AppLayout>
    );
}
