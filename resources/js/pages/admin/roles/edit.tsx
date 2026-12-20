import HeadingSmall from '@/components/heading-small';
import { RoleForm } from '@/components/roles/RoleForm';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as roleIndex } from '@/routes/role';
import { type BreadcrumbItem, SharedData } from '@/types';
import { Permissions } from '@/types/page-permission';
import { MenuItemForRole, Permission, Role } from '@/types/role';
import { Head, usePage } from '@inertiajs/react';

interface Props extends SharedData {
    role: Role;
    menuItems: MenuItemForRole[];
    allPermissions: Permission[];
    permissions: Permissions;
}

export default function RoleEdit({ role, menuItems, allPermissions }: Props) {
    const { t } = useTranslations();
    const { errors } = usePage().props as {
        errors: Record<string, string | string[]>;
    };

    const breadcrumbs: BreadcrumbItem[] = [
        {
            title: t('admin'),
            href: '/admin',
        },
        {
            title: t('sidebar.roles'),
            href: roleIndex.url(),
        },
        {
            title: role.name,
            href: '#',
        },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`${t('edit')} ${role.name}`} />

            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <div className="space-y-6">
                    <HeadingSmall
                        title={t('admin.edit_role')}
                        description={t('admin.update_role', {
                            name: role.name,
                        })}
                    />

                    <RoleForm
                        role={role}
                        menuItems={menuItems}
                        allPermissions={allPermissions}
                        errors={errors}
                        mode="edit"
                    />
                </div>
            </div>
        </AppLayout>
    );
}
