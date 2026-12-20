import { BackupStatusBadge } from '@/components/backup-status-badge';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import { Badge } from '@/components/ui/badge';
import AppLayout from '@/layouts/app-layout';
import {
    backup as backupDataSource,
    create as dataSourceCreate,
    index as dataSourcesIndex,
    testConnection,
} from '@/routes/data-sources';
import { type BreadcrumbItem, type SharedData } from '@/types';
import { type DataSource } from '@/types/backup';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head, router, usePage } from '@inertiajs/react';
import axios from 'axios';
import { Database, Play, PlugZap } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { toast } from 'sonner';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Data Sources', href: dataSourcesIndex.url() },
];

interface IndexProps {
    dataSources: PaginatedResponse<DataSource>;
}

export default function DataSourcesIndex({ dataSources }: IndexProps) {
    const { auth } = usePage<SharedData>().props;
    const isAdmin = Boolean(auth.user?.is_administrator);
    const [busyId, setBusyId] = useState<string | null>(null);

    const handleBackup = useCallback(async (ds: DataSource) => {
        setBusyId(`backup-${ds.id}`);
        try {
            const res = await axios.post(backupDataSource(ds.id).url);
            toast.success(res.data.message || `Backup started for ${ds.name}`);
            router.reload({ only: ['dataSources'] });
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : 'Failed to trigger backup';
            toast.error(msg);
        } finally {
            setBusyId(null);
        }
    }, []);

    const handleTest = useCallback(async (ds: DataSource) => {
        setBusyId(`test-${ds.id}`);
        try {
            const res = await axios.post(testConnection(ds.id).url);
            toast.success(res.data.message || 'Connection successful');
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : 'Connection failed';
            toast.error(msg);
        } finally {
            setBusyId(null);
        }
    }, []);

    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'custom',
                name: 'name',
                label: 'Name',
                sortable: true,
                transform: (_value, row: DataSource) => (
                    <div>
                        <div className="font-medium">{row.name}</div>
                        <div className="font-mono text-xs text-muted-foreground">
                            {row.host}:{row.port}
                        </div>
                    </div>
                ),
            },
            {
                type: 'text',
                name: 'database',
                label: 'Database',
                sortable: true,
                className: 'font-mono text-xs',
            },
            {
                type: 'custom',
                name: 'is_active',
                label: 'Status',
                sortable: true,
                transform: (_value, row: DataSource) => (
                    <Badge variant={row.is_active ? 'default' : 'secondary'}>
                        {row.is_active ? 'Active' : 'Inactive'}
                    </Badge>
                ),
            },
            {
                type: 'custom',
                name: 'latest_backup_log',
                label: 'Last Backup',
                sortable: false,
                transform: (_value, row: DataSource) =>
                    row.latest_backup_log ? (
                        <div className="flex flex-col gap-0.5">
                            <BackupStatusBadge status={row.latest_backup_log.status} />
                            {row.latest_backup_log.human_size && (
                                <span className="text-xs text-muted-foreground">
                                    {row.latest_backup_log.human_size}
                                </span>
                            )}
                        </div>
                    ) : (
                        <span className="text-xs text-muted-foreground">Never</span>
                    ),
            },
            {
                type: 'text',
                name: 'username',
                label: 'Username',
                sortable: false,
                hideOnMobile: true,
                className: 'font-mono text-xs text-muted-foreground',
            },
        ];
        return createDynamicColumns<DataSource>(configs);
    }, []);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Data Sources" />

            <div className="flex flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable<DataSource, unknown>
                    pageTitle="Data Sources"
                    pageSubtitle="Manage external MySQL database connections and trigger backups"
                    columns={columns}
                    data={dataSources}
                    onlyProps={['dataSources']}
                    enableSearch={true}
                    searchPlaceholder="Search name, host, database..."
                    filters={[
                        {
                            type: 'select',
                            identifier: 'is_active',
                            label: 'Status',
                            options: [
                                { label: 'Active', value: '1' },
                                { label: 'Inactive', value: '0' },
                            ],
                        },
                        {
                            type: 'select',
                            identifier: 'backup_status',
                            label: 'Last Backup',
                            options: [
                                { label: 'Completed', value: 'Completed' },
                                { label: 'Running', value: 'Running' },
                                { label: 'Partially Failed', value: 'Partially Failed' },
                                { label: 'Failed', value: 'Failed' },
                            ],
                        },
                    ]}
                    emptyState={{
                        icon: Database,
                        title: 'No data sources yet',
                        description: 'Register a MySQL database connection to start running backups.',
                    }}
                    actions={{
                        create: isAdmin
                            ? {
                                  type: 'route',
                                  label: 'Add Data Source',
                                  action: dataSourceCreate.url(),
                              }
                            : undefined,
                        edit: {
                            enabled: isAdmin,
                            baseUrl: dataSourcesIndex.url(),
                        },
                        delete: {
                            enabled: isAdmin,
                            baseUrl: dataSourcesIndex.url(),
                            name: 'data source',
                            value: 'name',
                        },
                        additionalActions: [
                            {
                                type: 'command',
                                label: 'Run Backup',
                                icon: <Play className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'beginning',
                                disabled: (row) => !row.is_active || busyId === `backup-${row.id}`,
                                disabledTooltip: (row) =>
                                    !row.is_active ? 'Inactive data sources cannot run backups' : undefined,
                                action: (row) => void handleBackup(row),
                            },
                            {
                                type: 'command',
                                label: 'Test Connection',
                                icon: <PlugZap className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'beginning',
                                disabled: (row) => busyId === `test-${row.id}`,
                                action: (row) => void handleTest(row),
                            },
                        ],
                    }}
                />
            </div>
        </AppLayout>
    );
}
