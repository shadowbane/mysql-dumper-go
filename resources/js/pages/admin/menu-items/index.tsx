import { DynamicIcon } from '@/components/dynamic-icon';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { ColumnConfig } from '@/components/ui/data-table/columns/types';
import { useFlashMessages } from '@/hooks/use-flash-messages';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import {
    create as menuItemsCreate,
    index as menuItemsIndex,
    reorder as menuItemsReorder,
} from '@/routes/menu-item';
import { type BreadcrumbItem, SharedData } from '@/types';
import { MenuItem, Role } from '@/types/menu-item';
import { Permissions } from '@/types/page-permission';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head } from '@inertiajs/react';
import { ArrowUpDown } from 'lucide-react';

interface Props extends SharedData {
    menuItems: PaginatedResponse<MenuItem>;
    permissions: Permissions;
}

const columnConfigs: ColumnConfig[] = [
    {
        type: 'text',
        name: 'name',
        label: 'Label',
    },
    {
        type: 'text',
        name: 'grouping',
        label: 'Grouping',
        transform: (value) => value || '-',
    },
    {
        type: 'custom',
        name: 'parent',
        label: 'Parent',
        sortable: false,
        transform: (_value, row) => row.parent?.name || '-',
    },
    {
        type: 'text',
        name: 'link',
        label: 'URL',
        transform: (value) => value || '-',
    },
    {
        type: 'custom',
        name: 'icon',
        label: 'Icon',
        sortable: false,
        transform: (_value, row) => {
            const iconName = row.icon;
            if (!iconName) return '-';
            return (
                <div className="flex items-center gap-2">
                    <DynamicIcon name={iconName} className="h-4 w-4" />
                    <span className="text-xs text-muted-foreground">
                        {iconName}
                    </span>
                </div>
            );
        },
    },
    {
        type: 'custom',
        name: 'roles',
        label: 'Roles',
        sortable: false,
        transform: (_value, row) => {
            const roles = row.roles || [];
            if (roles.length === 0) return 'All';
            return roles.map((r: Role) => r.name).join(', ');
        },
    },
];

export default function MenuItemsIndex({ menuItems, permissions }: Props) {
    useFlashMessages();
    const { t } = useTranslations();
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('admin.menu_items'), href: menuItemsIndex.url() },
    ];

    const columns = createDynamicColumns<MenuItem>(columnConfigs);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={t('admin.menu_items')} />
            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable
                    pageTitle={t('admin.side_menu')}
                    pageSubtitle={t('admin.manage_side_menu')}
                    columns={columns}
                    data={menuItems}
                    onlyProps={['menuItems']}
                    enableSearch={true}
                    searchPlaceholder={t('admin.search_menu_items')}
                    actions={{
                        create: permissions.create
                            ? {
                                  type: 'route',
                                  label: t('admin.create_menu_item'),
                                  action: menuItemsCreate.url(),
                              }
                            : undefined,
                        additionalActions: permissions.update
                            ? [
                                  {
                                      type: 'route',
                                      label: t('admin.reorder'),
                                      action: menuItemsReorder.url(),
                                      icon: <ArrowUpDown className="h-4 w-4" />,
                                      placement: 'top',
                                  },
                              ]
                            : undefined,
                        edit: {
                            enabled: permissions.update,
                            baseUrl: menuItemsIndex.url(),
                        },
                        delete: {
                            enabled: permissions.delete,
                            baseUrl: menuItemsIndex.url(),
                            name: 'menu item',
                            value: 'name',
                        },
                    }}
                />
            </div>
        </AppLayout>
    );
}
