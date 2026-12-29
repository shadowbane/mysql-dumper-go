import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import { type FilterProps } from '@/components/ui/data-table/filters/types';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as auditLogsIndex } from '@/routes/audit-logs';
import { index as userIndex } from '@/routes/user';
import { type BreadcrumbItem, type SharedData } from '@/types';
import {
    type ActivityLogRow,
    type AuditLogUserOption,
    type BrowserDetail,
} from '@/types/audit-log';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head, Link, router, usePage } from '@inertiajs/react';
import { ArrowLeft, Bot, Monitor, ScrollText, Smartphone, Tablet } from 'lucide-react';
import { useMemo, useState } from 'react';

interface AuditLogsPageProps {
    activities: PaginatedResponse<ActivityLogRow>;
    users: AuditLogUserOption[];
    logNames: string[];
    events: string[];
    selectedUser?: AuditLogUserOption | null;
}

function eventBadgeVariant(
    event: string | null,
): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (event) {
        case 'deleted':
        case 'account_deleted':
        case 'passkey_deleted':
        case 'failed_job_forgotten':
        case 'failed_jobs_flushed':
        case 'workflow_cancelled':
            return 'destructive';
        case 'created':
        case 'login':
        case 'passkey_added':
        case 'updated_binary':
            return 'default';
        case 'updated':
        case 'profile_updated':
        case 'password_updated':
        case 'impersonated':
            return 'secondary';
        default:
            return 'outline';
    }
}

function formatBrowserSummary(b: BrowserDetail | null | undefined): string {
    if (!b) return '—';
    const browser = [b.browserFamily, b.browserVersion].filter(Boolean).join(' ');
    const os = [b.osFamily, b.osVersion].filter(Boolean).join(' ');
    if (browser && os) return `${browser} · ${os}`;
    if (browser) return browser;
    if (os) return os;
    if (b.userAgent) return b.userAgent.slice(0, 40);
    return '—';
}

function DeviceIcon({ b }: { b: BrowserDetail | null | undefined }) {
    if (!b) return null;
    if (b.isBot) return <Bot className="h-3.5 w-3.5 text-muted-foreground" />;
    if (b.isMobile) return <Smartphone className="h-3.5 w-3.5 text-muted-foreground" />;
    if (b.isTablet) return <Tablet className="h-3.5 w-3.5 text-muted-foreground" />;
    return <Monitor className="h-3.5 w-3.5 text-muted-foreground" />;
}

export default function AuditLogsIndex({
    activities,
    users = [],
    logNames = [],
    events = [],
    selectedUser = null,
}: AuditLogsPageProps) {
    const { t } = useTranslations();
    const { url: pageUrl, props: pageProps } = usePage<SharedData>();
    const [selectedRow, setSelectedRow] = useState<ActivityLogRow | null>(null);

    const hasActiveUserFilter = Boolean(
        new URLSearchParams(pageUrl.split('?')[1] ?? '').get('user')?.trim(),
    );

    const handleViewAllLogs = () => {
        const uid = pageProps.auth?.user?.id ?? 'guest';
        try {
            window.localStorage.removeItem(`datatable:filters:v1:${uid}:/audit-logs`);
        } catch {
            // Ignore storage errors.
        }
        router.visit(auditLogsIndex.url(), { preserveState: false });
    };

    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: userIndex.url() },
        { title: t('admin.audit_logs'), href: auditLogsIndex.url() },
    ];

    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'datetime',
                name: 'created_at',
                label: t('admin.timestamp'),
                sortable: true,
            },
            {
                type: 'custom',
                name: 'causer_id',
                label: t('admin.user'),
                sortable: false,
                transform: (_val, row: ActivityLogRow) => {
                    if (row.causer_name) {
                        return (
                            <div className="min-w-0">
                                <div className="truncate font-medium">{row.causer_name}</div>
                                {row.causer_email && (
                                    <div className="truncate text-xs text-muted-foreground">
                                        {row.causer_email}
                                    </div>
                                )}
                            </div>
                        );
                    }
                    return <Badge variant="outline">System</Badge>;
                },
            },
            {
                type: 'custom',
                name: 'log_name',
                label: 'Log',
                sortable: true,
                transform: (_val, row: ActivityLogRow) =>
                    row.log_name ? (
                        <Badge variant="outline" className="font-mono text-xs">
                            {row.log_name}
                        </Badge>
                    ) : (
                        <span className="text-xs text-muted-foreground">—</span>
                    ),
            },
            {
                type: 'custom',
                name: 'event',
                label: 'Event',
                sortable: true,
                transform: (_val, row: ActivityLogRow) =>
                    row.event ? (
                        <Badge variant={eventBadgeVariant(row.event)} className="text-xs">
                            {row.event}
                        </Badge>
                    ) : (
                        <span className="text-xs text-muted-foreground">—</span>
                    ),
            },
            {
                type: 'custom',
                name: 'description',
                label: t('admin.description'),
                sortable: false,
                transform: (_val, row: ActivityLogRow) => (
                    <div className="min-w-0">
                        <div className="truncate">{row.description}</div>
                        {row.subject_type && (
                            <div className="truncate font-mono text-xs text-muted-foreground">
                                {row.subject_type}
                                {row.subject_id ? ` #${row.subject_id}` : ''}
                            </div>
                        )}
                    </div>
                ),
            },
            {
                type: 'custom',
                name: 'ip',
                label: 'IP',
                sortable: true,
                hideOnMobile: true,
                transform: (_val, row: ActivityLogRow) => (
                    <span className="font-mono text-xs text-muted-foreground">
                        {row.ip || '—'}
                    </span>
                ),
            },
            {
                type: 'custom',
                name: 'browser_detail',
                label: 'Device / Browser',
                sortable: false,
                hideOnMobile: true,
                transform: (_val, row: ActivityLogRow) => (
                    <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                        <DeviceIcon b={row.browser_detail} />
                        <span className="max-w-[200px] truncate">
                            {formatBrowserSummary(row.browser_detail)}
                        </span>
                    </div>
                ),
            },
        ];
        return createDynamicColumns<ActivityLogRow>(configs);
    }, [t]);

    const filters: FilterProps[] = [
        {
            type: 'combobox',
            identifier: 'user',
            label: t('admin.user'),
            options: users.map((u) => ({
                value: String(u.id),
                label: `${u.name} (${u.email})`,
            })),
            multiple: true,
        },
        {
            type: 'select',
            identifier: 'log_name',
            label: 'Log',
            options: logNames.map((n) => ({ value: n, label: n })),
            multiple: true,
        },
        {
            type: 'select',
            identifier: 'event',
            label: 'Event',
            options: events.map((e) => ({ value: e, label: e })),
            multiple: true,
        },
        {
            type: 'date_range',
            identifier: 'date',
            label: 'Date',
        },
    ];

    const impersonatorAdminId =
        selectedRow?.properties && typeof selectedRow.properties.impersonator_admin_id !== 'undefined'
            ? String(selectedRow.properties.impersonator_admin_id)
            : null;

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={t('admin.audit_logs')} />
            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                {selectedUser && hasActiveUserFilter && (
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-4 py-2.5 text-sm">
                        <div className="flex items-center gap-2">
                            <ScrollText className="h-4 w-4 text-muted-foreground" />
                            <span>
                                Showing audit logs for{' '}
                                <span className="font-semibold">{selectedUser.name}</span>{' '}
                                <span className="text-muted-foreground">({selectedUser.email})</span>
                            </span>
                        </div>
                        <div className="flex items-center gap-2">
                            <Button variant="ghost" size="sm" asChild>
                                <Link href={userIndex.url()}>
                                    <ArrowLeft className="mr-1.5 h-3.5 w-3.5" />
                                    Back to Users
                                </Link>
                            </Button>
                            <Button variant="outline" size="sm" onClick={handleViewAllLogs}>
                                View all logs
                            </Button>
                        </div>
                    </div>
                )}

                <DataTable<ActivityLogRow, unknown>
                    pageTitle={t('admin.audit_logs')}
                    pageSubtitle={t('admin.view_system_activity')}
                    columns={columns}
                    data={activities}
                    onlyProps={['activities', 'selectedUser']}
                    enableSearch={true}
                    searchPlaceholder={t('admin.search_activities')}
                    filters={filters}
                    emptyState={{
                        icon: ScrollText,
                        title: 'No audit logs recorded yet',
                        description:
                            'User logins, configuration changes, and system actions will appear here.',
                    }}
                    rowClick={{
                        enabled: true,
                        action: 'function',
                        onClick: (row) => setSelectedRow(row),
                        stopPropagation: true,
                    }}
                />
            </div>

            <Dialog open={Boolean(selectedRow)} onOpenChange={(open) => !open && setSelectedRow(null)}>
                <DialogContent className="max-w-2xl">
                    <DialogHeader>
                        <DialogTitle>{selectedRow?.description || 'Activity Detail'}</DialogTitle>
                        <DialogDescription>
                            {selectedRow?.created_at
                                ? new Date(selectedRow.created_at).toLocaleString()
                                : ''}
                        </DialogDescription>
                    </DialogHeader>

                    {selectedRow && (
                        <div className="space-y-4 text-sm">
                            <div className="grid grid-cols-2 gap-3 rounded-lg border p-3">
                                <div>
                                    <div className="text-xs text-muted-foreground">Actor</div>
                                    <div className="font-medium">
                                        {selectedRow.causer_name
                                            ? `${selectedRow.causer_name} (${selectedRow.causer_email})`
                                            : 'System'}
                                    </div>
                                </div>
                                <div>
                                    <div className="text-xs text-muted-foreground">IP Address</div>
                                    <div className="font-mono">{selectedRow.ip || '—'}</div>
                                </div>
                                <div>
                                    <div className="text-xs text-muted-foreground">Log / Event</div>
                                    <div className="flex items-center gap-1.5 pt-0.5">
                                        {selectedRow.log_name && (
                                            <Badge variant="outline" className="font-mono text-xs">
                                                {selectedRow.log_name}
                                            </Badge>
                                        )}
                                        {selectedRow.event && (
                                            <Badge variant={eventBadgeVariant(selectedRow.event)}>
                                                {selectedRow.event}
                                            </Badge>
                                        )}
                                    </div>
                                </div>
                                <div>
                                    <div className="text-xs text-muted-foreground">Subject</div>
                                    <div className="font-mono text-xs">
                                        {selectedRow.subject_type
                                            ? `${selectedRow.subject_type}${selectedRow.subject_id ? ` #${selectedRow.subject_id}` : ''}`
                                            : '—'}
                                    </div>
                                </div>
                                {impersonatorAdminId && (
                                    <div className="col-span-2">
                                        <div className="text-xs text-muted-foreground">
                                            Impersonator Admin ID
                                        </div>
                                        <div className="font-mono">#{impersonatorAdminId}</div>
                                    </div>
                                )}
                                {selectedRow.batch_uuid && (
                                    <div className="col-span-2">
                                        <div className="text-xs text-muted-foreground">Batch UUID</div>
                                        <div className="font-mono text-xs">{selectedRow.batch_uuid}</div>
                                    </div>
                                )}
                            </div>

                            {selectedRow.browser_detail && (
                                <div className="space-y-1.5 rounded-lg border p-3">
                                    <div className="text-xs font-medium text-muted-foreground">
                                        Device & Browser
                                    </div>
                                    <div className="font-medium">
                                        {formatBrowserSummary(selectedRow.browser_detail)}
                                        {selectedRow.browser_detail.deviceFamily
                                            ? ` (${selectedRow.browser_detail.deviceFamily})`
                                            : ''}
                                    </div>
                                    {selectedRow.browser_detail.userAgent && (
                                        <div className="break-all font-mono text-xs text-muted-foreground">
                                            {selectedRow.browser_detail.userAgent}
                                        </div>
                                    )}
                                </div>
                            )}

                            {selectedRow.properties &&
                                Object.keys(selectedRow.properties).length > 0 && (
                                    <div className="space-y-1.5">
                                        <div className="text-xs font-medium text-muted-foreground">
                                            Properties
                                        </div>
                                        <pre className="max-h-64 overflow-auto rounded-lg border bg-muted/50 p-3 font-mono text-xs">
                                            {JSON.stringify(selectedRow.properties, null, 2)}
                                        </pre>
                                    </div>
                                )}
                        </div>
                    )}
                </DialogContent>
            </Dialog>
        </AppLayout>
    );
}
