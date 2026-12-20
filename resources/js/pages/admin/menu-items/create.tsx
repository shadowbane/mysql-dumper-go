import HeadingSmall from '@/components/heading-small';
import { MenuItemForm } from '@/components/menu-items/MenuItemForm';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as menuItemsIndex } from '@/routes/menu-item';
import { type BreadcrumbItem, SharedData } from '@/types';
import { ParentOption, Role } from '@/types/menu-item';
import { Permissions } from '@/types/page-permission';
import { Head, usePage } from '@inertiajs/react';

interface Props extends SharedData {
    parents: ParentOption[];
    roles: Role[];
    permissions: Permissions;
}

export default function MenuItemCreate({ parents, roles }: Props) {
    const { t } = useTranslations();
    const { errors } = usePage().props as {
        errors: Record<string, string | string[]>;
    };
    const title = t('admin.create_menu_item');
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('admin.menu_items'), href: menuItemsIndex.url() },
        { title: t('create'), href: '#' },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={title} />

            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <div className="space-y-6">
                    <HeadingSmall
                        title={title}
                        description={t('admin.add_menu_item')}
                    />

                    <MenuItemForm
                        parents={parents}
                        roles={roles}
                        errors={errors}
                        mode="create"
                    />
                </div>
            </div>
        </AppLayout>
    );
}
