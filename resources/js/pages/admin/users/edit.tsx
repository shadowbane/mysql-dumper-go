import Heading from '@/components/heading';
import { Button } from '@/components/ui/button';
import { BackupUserForm } from '@/components/users/BackupUserForm';
import AppLayout from '@/layouts/app-layout';
import { index as auditLogsIndex } from '@/routes/audit-logs';
import { edit as userEdit, index as userIndex } from '@/routes/user';
import { type BreadcrumbItem, type User } from '@/types';
import { type DataSource } from '@/types/backup';
import { Head, Link } from '@inertiajs/react';
import { formatDistanceToNow } from 'date-fns';
import { ScrollText } from 'lucide-react';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
}

function formatUserTimestamp(value?: string | null): string {
    if (!value) return 'Never';
    const d = new Date(value);
    return `${formatDistanceToNow(d, { addSuffix: true })} (${d.toLocaleString()})`;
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
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <Heading
                        title={`Edit ${user.name}`}
                        description="Update roles and assigned data sources"
                    />
                    <Button variant="outline" size="sm" asChild>
                        <Link href={auditLogsIndex.url({ query: { user: user.id } })}>
                            <ScrollText className="mr-1.5 h-4 w-4" />
                            View Audit Logs
                        </Link>
                    </Button>
                </div>

                <div className="grid grid-cols-1 gap-3 rounded-lg border bg-muted/30 px-4 py-3 text-xs sm:grid-cols-2">
                    <div>
                        <span className="text-muted-foreground">Last Login: </span>
                        <span className="font-medium">
                            {formatUserTimestamp(user.last_login_at)}
                        </span>
                    </div>
                    <div>
                        <span className="text-muted-foreground">Last Active: </span>
                        <span className="font-medium">
                            {formatUserTimestamp(user.last_active_at)}
                        </span>
                    </div>
                </div>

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
