import { Badge } from '@/components/ui/badge';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import AppLayout from '@/layouts/app-layout';
import { create as scheduleCreate, index as schedulesIndex } from '@/routes/schedules';
import { type BreadcrumbItem } from '@/types';
import { type DataSource, type Schedule } from '@/types/backup';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head } from '@inertiajs/react';
import { format } from 'date-fns';
import { CalendarClock } from 'lucide-react';
import { useMemo } from 'react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Schedules', href: schedulesIndex.url() },
];

interface SchedulesIndexProps {
    schedules: PaginatedResponse<Schedule>;
    dataSources?: DataSource[];
}

export default function SchedulesIndex({ schedules, dataSources = [] }: SchedulesIndexProps) {
    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'custom',
                name: 'name',
                label: 'Name',
                sortable: true,
                transform: (_value, row: Schedule) => (
                    <div>
                        <div className="font-medium">{row.name}</div>
                        {row.description && (
                            <div className="mt-0.5 text-xs text-muted-foreground">
                                {row.description}
                            </div>
                        )}
                    </div>
                ),
            },
            {
                type: 'text',
                name: 'human_time',
                label: 'Time (UTC)',
                sortable: false,
                className: 'font-mono text-xs',
            },
            {
                type: 'text',
                name: 'human_days',
                label: 'Days',
                sortable: false,
                className: 'text-sm',
            },
            {
                type: 'custom',
                name: 'data_sources',
                label: 'Sources',
                sortable: false,
                hideOnMobile: true,
                transform: (_value, row: Schedule) => {
                    const count = row.data_sources?.length ?? 0;
                    return (
                        <span className="text-sm text-muted-foreground">
                            {count} {count === 1 ? 'source' : 'sources'}
                        </span>
                    );
                },
            },
            {
                type: 'custom',
                name: 'is_active',
                label: 'Status',
                sortable: true,
                transform: (_value, row: Schedule) => (
                    <Badge variant={row.is_active ? 'default' : 'secondary'}>
                        {row.is_active ? 'Active' : 'Paused'}
                    </Badge>
                ),
            },
            {
                type: 'text',
                name: 'last_run_at',
                label: 'Last Run',
                sortable: true,
                hideOnMobile: true,
                transformEmpty: true,
                className: 'text-xs text-muted-foreground',
                transform: (value) =>
                    value ? format(new Date(String(value)), 'dd LLL y HH:mm') : 'Never',
            },
        ];
        return createDynamicColumns<Schedule>(configs);
    }, []);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Schedules" />

            <div className="flex flex-1 flex-col gap-4 rounded-xl p-4">
                <DataTable<Schedule, unknown>
                    pageTitle="Schedules"
                    pageSubtitle="Configure automated UTC backup schedules"
                    columns={columns}
                    data={schedules}
                    onlyProps={['schedules']}
                    enableSearch={true}
                    searchPlaceholder="Search schedule name or description..."
                    filters={[
                        {
                            type: 'select',
                            identifier: 'is_active',
                            label: 'Status',
                            options: [
                                { label: 'Active', value: '1' },
                                { label: 'Paused', value: '0' },
                            ],
                        },
                        ...(dataSources.length > 0
                            ? [
                                  {
                                      type: 'select' as const,
                                      identifier: 'data_source_id',
                                      label: 'Data Source',
                                      options: dataSources.map((ds) => ({
                                          label: ds.name,
                                          value: ds.id,
                                      })),
                                  },
                              ]
                            : []),
                    ]}
                    emptyState={{
                        icon: CalendarClock,
                        title: 'No schedules created yet',
                        description: 'Create an automated backup schedule to run backups on specific days and times.',
                    }}
                    rowClick={{
                        enabled: true,
                        action: 'route',
                        route: schedulesIndex.url(),
                        routeParam: 'id',
                        stopPropagation: true,
                        excludeClickOnColumns: ['actions'],
                    }}
                    actions={{
                        create: {
                            type: 'route',
                            label: 'New Schedule',
                            action: scheduleCreate.url(),
                        },
                        preview: {
                            enabled: true,
                            baseUrl: schedulesIndex.url(),
                        },
                        edit: {
                            enabled: true,
                            baseUrl: schedulesIndex.url(),
                        },
                        delete: {
                            enabled: true,
                            baseUrl: schedulesIndex.url(),
                            name: 'schedule',
                            value: 'name',
                        },
                    }}
                />
            </div>
        </AppLayout>
    );
}
