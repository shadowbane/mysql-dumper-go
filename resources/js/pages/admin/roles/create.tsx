import HeadingSmall from '@/components/heading-small';
import { RoleForm } from '@/components/roles/RoleForm';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as roleIndex } from '@/routes/role';
import { type BreadcrumbItem, SharedData } from '@/types';
import { Permissions } from '@/types/page-permission';
import { MenuItemForRole, Permission } from '@/types/role';
import { Head, usePage } from '@inertiajs/react';

interface Props extends SharedData {
    menuItems: MenuItemForRole[];
    allPermissions: Permission[];
    permissions: Permissions;
}

export default function RoleCreate({ menuItems, allPermissions }: Props) {
    const { t } = useTranslations();
    const { errors } = usePage().props as {
        errors: Record<string, string | string[]>;
    };
    const title = t('admin.create_role');
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('sidebar.roles'), href: roleIndex.url() },
        { title: t('create'), href: '#' },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={title} />

            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <div className="space-y-6">
                    <HeadingSmall
                        title={title}
                        description={t('admin.add_role')}
                    />

                    <RoleForm
                        menuItems={menuItems}
                        allPermissions={allPermissions}
                        errors={errors}
                        mode="create"
                    />
                </div>
            </div>
        </AppLayout>
    );
}
