import Heading from '@/components/heading';
import { BackupUserForm } from '@/components/users/BackupUserForm';
import AppLayout from '@/layouts/app-layout';
import { edit as userEdit, index as userIndex } from '@/routes/user';
import { type BreadcrumbItem, type User } from '@/types';
import { type DataSource } from '@/types/backup';
import { Head } from '@inertiajs/react';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
}

export default function UserEdit({
    user,
    roles = [],
    dataSources = [],
    userRoles = [],
    userDataSources = [],
}: {
    user: User;
    roles: RoleItem[];
    dataSources: DataSource[];
    userRoles: number[];
    userDataSources: string[];
}) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Users', href: userIndex().url },
        { title: user.name, href: userEdit(user.id).url },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Edit ${user.name}`} />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title={`Edit ${user.name}`} description="Update roles and assigned data sources" />
                <BackupUserForm
                    user={user}
                    roles={roles}
                    dataSources={dataSources}
                    initialRoleIds={userRoles}
                    initialDataSourceIds={userDataSources}
                />
            </div>
        </AppLayout>
    );
}
