import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type BadgeVariant } from '@/components/ui/data-table/columns/types';
import AppLayout from '@/layouts/app-layout';
import { index as backupLogsIndex } from '@/routes/backup-logs';
import { type BreadcrumbItem } from '@/types';
import { type BackupLog, type DataSource } from '@/types/backup';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head } from '@inertiajs/react';
import { format } from 'date-fns';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Backup Logs', href: backupLogsIndex().url },
];

interface Props {
    backupLogs: PaginatedResponse<BackupLog>;
    dataSources: DataSource[];
}

export default function BackupLogsIndex({ backupLogs, dataSources }: Props) {
    const getStatusVariant = (status: string): BadgeVariant => {
        switch (status) {
            case 'Completed':
                return 'default';
            case 'Running':
            case 'Backup Ready':
            case 'Storing to Destinations':
            case 'Partially Failed':
                return 'outline';
            case 'Failed':
                return 'destructive';
            case 'Pending':
                return 'secondary';
            default:
                return 'secondary';
        }
    };

    const normalizeType = (type: string) => {
        const lower = (type || '').toLowerCase();
        if (lower === 'manual') return 'Manual';
        if (lower === 'automated') return 'Automated';
        return type;
    };

    const getTypeVariant = (type: string): BadgeVariant => {
        return normalizeType(type) === 'Manual' ? 'default' : 'secondary';
    };

    const renderDataSource = (_value: unknown, row: BackupLog) => {
        return row.data_source?.name || 'Unknown';
    };

    const renderDuration = (_value: unknown, row: BackupLog) => {
        return row.human_duration || 'N/A';
    };

    const renderFileStatus = (_value: unknown, row: BackupLog) => {
        if ((row.files?.length ?? 0) === 0 && row.status === 'Completed') {
            return 'Deleted';
        }
        return row.is_file_available ? 'Available' : 'N/A';
    };

    const getFileStatusVariant = (row: BackupLog): BadgeVariant => {
        if ((row.files?.length ?? 0) === 0 && row.status === 'Completed') {
            return 'destructive';
        }
        return row.is_file_available ? 'default' : 'secondary';
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Backup Logs" />

            <div className="flex flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable
                    pageTitle="Backup Logs"
                    data={backupLogs}
                    onlyProps={['backupLogs']}
                    enableSearch={false}
                    columns={createDynamicColumns<BackupLog>([
                        {
                            label: 'Data Source',
                            name: 'data_source',
                            type: 'text',
                            sortable: true,
                            transform: (_value, row) => renderDataSource(_value, row as BackupLog),
                            className: 'font-medium',
                        },
                        {
                            label: 'Status',
                            name: 'status',
                            type: 'badge',
                            sortable: false,
                            transformVariant: (value) => getStatusVariant(String(value ?? '')),
                        },
                        {
                            label: 'Type',
                            name: 'type',
                            type: 'badge',
                            sortable: false,
                            transform: (value) => normalizeType(String(value ?? '')),
                            transformVariant: (value) => getTypeVariant(String(value ?? '')),
                        },
                        {
                            label: 'Size',
                            name: 'human_size',
                            type: 'text',
                            sortable: false,
                        },
                        {
                            label: 'Duration',
                            name: 'human_duration',
                            type: 'text',
                            sortable: false,
                            transform: (_value, row) => renderDuration(_value, row as BackupLog),
                        },
                        {
                            label: 'File Status',
                            name: 'file_deleted_at',
                            type: 'badge',
                            sortable: false,
                            transform: (_value, row) => renderFileStatus(_value, row as BackupLog),
                            transformVariant: (_value, row) => getFileStatusVariant(row as BackupLog),
                        },
                        {
                            label: 'Locked',
                            name: 'locked',
                            type: 'badge',
                            sortable: false,
                            transform: (value) => (value ? 'Locked' : 'Unlocked'),
                            transformVariant: (value) => (value ? 'default' : 'secondary'),
                        },
                        {
                            label: 'Created',
                            name: 'created_at',
                            type: 'text',
                            sortable: true,
                            transform: (value) => format(new Date(String(value)), 'dd LLL y HH:mm:ss'),
                        },
                    ])}
                    filters={[
                        {
                            type: 'date_range',
                            identifier: 'date',
                            label: 'Date Range',
                            options: {
                                timePicker: true,
                                timePickerIncrement: 30,
                                showDropdowns: true,
                            },
                        },
                        {
                            type: 'select',
                            identifier: 'data_source_id',
                            label: 'Data Source',
                            options: (dataSources ?? []).map((ds) => ({
                                label: ds.name,
                                value: ds.id,
                            })),
                        },
                        {
                            type: 'select',
                            identifier: 'status',
                            label: 'Status',
                            options: [
                                { label: 'Pending', value: 'Pending' },
                                { label: 'Running', value: 'Running' },
                                { label: 'Backup Ready', value: 'Backup Ready' },
                                { label: 'Partially Failed', value: 'Partially Failed' },
                                { label: 'Completed', value: 'Completed' },
                                { label: 'Failed', value: 'Failed' },
                            ],
                        },
                        {
                            type: 'select',
                            identifier: 'type',
                            label: 'Type',
                            options: [
                                { label: 'Manual', value: 'Manual' },
                                { label: 'Automated', value: 'Automated' },
                            ],
                        },
                        {
                            type: 'select',
                            identifier: 'locked',
                            label: 'Locked',
                            options: [
                                { label: 'Unlocked', value: 0 },
                                { label: 'Locked', value: 1 },
                            ],
                        },
                    ]}
                    rowClick={{
                        enabled: true,
                        action: 'route',
                        route: backupLogsIndex.url(),
                        routeParam: 'id',
                        stopPropagation: true,
                        excludeClickOnColumns: ['actions', 'expander'],
                    }}
                />
            </div>
        </AppLayout>
    );
}
