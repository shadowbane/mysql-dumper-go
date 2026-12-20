import Heading from '@/components/heading';
import { BackupUserForm } from '@/components/users/BackupUserForm';
import AppLayout from '@/layouts/app-layout';
import { create as userCreate, index as userIndex } from '@/routes/user';
import { type BreadcrumbItem } from '@/types';
import { type DataSource } from '@/types/backup';
import { Head } from '@inertiajs/react';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
}

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Users', href: userIndex().url },
    { title: 'Create', href: userCreate().url },
];

export default function UserCreate({
    roles = [],
    dataSources = [],
}: {
    roles: RoleItem[];
    dataSources: DataSource[];
}) {
    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Create User" />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title="Create User" description="Add a user and assign roles and database access" />
                <BackupUserForm roles={roles} dataSources={dataSources} />
            </div>
        </AppLayout>
    );
}
