import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import { Switch } from '@/components/ui/switch';
import AppLayout from '@/layouts/app-layout';
import {
    capacity as destinationCapacity,
    create as destinationCreate,
    index as destinationsIndex,
    testConnection,
    toggle as destinationToggle,
} from '@/routes/destinations';
import { type BreadcrumbItem } from '@/types';
import { type BackupDestination, type DestinationStorageCapacity } from '@/types/destination';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head, router } from '@inertiajs/react';
import axios from 'axios';
import {
    Cloud,
    FolderOpen,
    HardDrive,
    Info,
    KeyRound,
    PlugZap,
    Power,
    RefreshCw,
    ShieldCheck,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { toast } from 'sonner';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Destinations', href: destinationsIndex.url() },
];

interface DestinationsIndexProps {
    destinations: PaginatedResponse<BackupDestination>;
    usingEnvFallback: boolean;
    envFallbackCount: number;
}

function driverBadge(driver: BackupDestination['driver']) {
    switch (driver) {
        case 's3':
            return (
                <Badge variant="secondary" className="gap-1">
                    <Cloud className="h-3 w-3" />
                    S3
                </Badge>
            );
        case 'sftp':
            return (
                <Badge variant="secondary" className="gap-1">
                    <KeyRound className="h-3 w-3" />
                    SFTP (Key)
                </Badge>
            );
        default:
            return (
                <Badge variant="outline" className="gap-1">
                    <FolderOpen className="h-3 w-3" />
                    Local
                </Badge>
            );
    }
}

function targetSummary(dest: BackupDestination): string {
    const cfg = dest.config ?? {};
    if (dest.driver === 's3') {
        const parts = [cfg.bucket, cfg.region].filter(Boolean);
        return parts.join(' · ') || '—';
    }
    if (dest.driver === 'sftp') {
        return cfg.host ? `${cfg.username ? `${cfg.username}@` : ''}${cfg.host}:${cfg.port || 22}` : '—';
    }
    return cfg.root || 'storage/app/private';
}

function DestinationStorageCell({ row }: { row: BackupDestination }) {
    const supportsCapacity = row.driver === 'local' || row.driver === 'sftp';
    const [capacity, setCapacity] = useState<DestinationStorageCapacity | null>(
        row.storage_capacity ?? null,
    );
    const [loading, setLoading] = useState(false);
    const [errorMsg, setErrorMsg] = useState<string | null>(null);
    const fetchedIdRef = useRef<string | null>(null);

    const loadCapacity = useCallback(
        async (refresh = false, isCancelled?: () => boolean) => {
            setLoading(true);
            setErrorMsg(null);
            try {
                const url = refresh
                    ? destinationCapacity.url(row.id, { query: { refresh: 1 } })
                    : destinationCapacity.url(row.id);
                const res = await axios.get<{ capacity: DestinationStorageCapacity }>(url);
                if (!isCancelled?.() && res.data?.capacity) {
                    setCapacity(res.data.capacity);
                }
            } catch (err: unknown) {
                if (!isCancelled?.()) {
                    const msg =
                        axios.isAxiosError(err) && err.response?.data?.message
                            ? String(err.response.data.message)
                            : 'Disk info unavailable';
                    setErrorMsg(msg);
                }
            } finally {
                if (!isCancelled?.()) {
                    setLoading(false);
                }
            }
        },
        [row.id],
    );

    useEffect(() => {
        if (!supportsCapacity) {
            return;
        }
        if (row.storage_capacity) {
            setCapacity((prev) =>
                prev?.checked_at === row.storage_capacity?.checked_at
                    ? prev
                    : (row.storage_capacity ?? null),
            );
            fetchedIdRef.current = row.id;
            return;
        }
        if (fetchedIdRef.current === row.id) {
            return;
        }
        fetchedIdRef.current = row.id;

        let cancelled = false;
        void loadCapacity(false, () => cancelled);
        return () => {
            cancelled = true;
        };
    }, [row.id, supportsCapacity, row.storage_capacity, loadCapacity]);

    const barColor =
        capacity && capacity.used_percent >= 90
            ? 'bg-destructive'
            : capacity && capacity.used_percent >= 80
              ? 'bg-amber-500'
              : 'bg-emerald-500';

    return (
        <div className="space-y-1">
            <div className="flex items-baseline gap-1.5">
                <span className="font-mono text-xs font-medium text-foreground">
                    {row.human_storage_size || '0 B'}
                </span>
                <span className="text-xs text-muted-foreground">
                    · {row.files_count === 1 ? '1 file' : `${row.files_count ?? 0} files`}
                </span>
            </div>

            {supportsCapacity &&
                (capacity ? (
                    <div className="space-y-1" data-no-row-click="true">
                        <div
                            className="h-1.5 w-36 overflow-hidden rounded-full bg-muted"
                            title={`${capacity.human_used} used (${capacity.used_percent}%) · ${capacity.human_available} free of ${capacity.human_total}`}
                        >
                            <div
                                className={`h-full rounded-full transition-all ${barColor}`}
                                style={{
                                    width: `${Math.min(100, Math.max(0, capacity.used_percent))}%`,
                                }}
                            />
                        </div>
                        <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                            <span>
                                {capacity.human_available} free / {capacity.human_total}
                            </span>
                            <button
                                type="button"
                                onClick={() => void loadCapacity(true)}
                                disabled={loading}
                                title="Refresh disk capacity"
                                aria-label={`Refresh disk capacity for ${row.name}`}
                                className="inline-flex items-center rounded p-0.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:opacity-50"
                            >
                                <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
                            </button>
                        </div>
                    </div>
                ) : loading ? (
                    <div className="text-[11px] text-muted-foreground">Checking disk…</div>
                ) : errorMsg ? (
                    <div
                        className="flex items-center gap-1 text-[11px] text-muted-foreground"
                        data-no-row-click="true"
                    >
                        <span title={errorMsg}>Disk info unavailable</span>
                        <button
                            type="button"
                            onClick={() => void loadCapacity(true)}
                            title="Retry disk capacity check"
                            aria-label={`Retry disk capacity for ${row.name}`}
                            className="inline-flex items-center rounded p-0.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
                        >
                            <RefreshCw className="h-3 w-3" />
                        </button>
                    </div>
                ) : null)}
        </div>
    );
}

export default function DestinationsIndex({
    destinations,
    usingEnvFallback,
    envFallbackCount,
}: DestinationsIndexProps) {
    const [busyId, setBusyId] = useState<string | null>(null);

    const handleTest = useCallback(async (dest: BackupDestination) => {
        setBusyId(`test-${dest.id}`);
        try {
            const res = await axios.post(testConnection.url(dest.id));
            toast.success(res.data.message || `${dest.name}: connection successful.`);
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : `${dest.name}: connection failed.`;
            toast.error(msg);
        } finally {
            setBusyId(null);
        }
    }, []);

    const handleToggle = useCallback((dest: BackupDestination) => {
        router.post(destinationToggle.url(dest.id), {}, { preserveScroll: true });
    }, []);

    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'custom',
                name: 'name',
                label: 'Name',
                sortable: true,
                transform: (_value, row: BackupDestination) => (
                    <div>
                        <div className="font-medium">{row.name}</div>
                        {row.has_secrets && (
                            <div className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
                                <ShieldCheck className="h-3 w-3 text-emerald-600 dark:text-emerald-400" />
                                ML-KEM-1024 encrypted
                            </div>
                        )}
                    </div>
                ),
            },
            {
                type: 'custom',
                name: 'driver',
                label: 'Driver',
                sortable: true,
                transform: (_value, row: BackupDestination) => driverBadge(row.driver),
            },
            {
                type: 'custom',
                name: 'disk',
                label: 'Disk / Path',
                sortable: true,
                transform: (_value, row: BackupDestination) => (
                    <div>
                        <code className="rounded bg-muted px-1.5 py-0.5 text-xs">{row.disk}</code>
                        {row.path && (
                            <div className="mt-0.5 font-mono text-xs text-muted-foreground">
                                /{row.path}
                            </div>
                        )}
                    </div>
                ),
            },
            {
                type: 'custom',
                name: 'target',
                label: 'Target',
                sortable: false,
                hideOnMobile: true,
                transform: (_value, row: BackupDestination) => (
                    <span className="font-mono text-xs">{targetSummary(row)}</span>
                ),
            },
            {
                type: 'custom',
                name: 'storage',
                label: 'Storage',
                sortable: false,
                transform: (_value, row: BackupDestination) => <DestinationStorageCell row={row} />,
            },
            {
                type: 'custom',
                name: 'is_active',
                label: 'Active',
                sortable: true,
                transform: (_value, row: BackupDestination) => (
                    <div data-no-row-click="true">
                        <Switch
                            checked={row.is_active}
                            onCheckedChange={() => handleToggle(row)}
                            aria-label={`Toggle ${row.name}`}
                        />
                    </div>
                ),
            },
        ];
        return createDynamicColumns<BackupDestination>(configs);
    }, [handleToggle]);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Backup Destinations" />

            <div className="flex flex-1 flex-col gap-4 rounded-xl p-4">
                {usingEnvFallback && (
                    <Alert>
                        <Info className="h-4 w-4" />
                        <AlertTitle>
                            Using .env BACKUP_DESTINATIONS fallback ({envFallbackCount} configured)
                        </AlertTitle>
                        <AlertDescription>
                            No database-managed destinations exist yet, so backups currently use your{' '}
                            <code>.env</code> configuration. Adding a destination here switches backups to
                            database-managed destinations while keeping legacy <code>.env</code> archives
                            downloadable.
                        </AlertDescription>
                    </Alert>
                )}

                <DataTable<BackupDestination, unknown>
                    pageTitle="Backup Destinations"
                    pageSubtitle="Configure multiple Local, S3-compatible, and SSH-key SFTP targets with post-quantum encrypted credentials."
                    columns={columns}
                    data={destinations}
                    onlyProps={['destinations']}
                    enableSearch={true}
                    searchPlaceholder="Search name, disk, path..."
                    scrollMode={usingEnvFallback ? 'page' : 'container'}
                    filters={[
                        {
                            type: 'select',
                            identifier: 'driver',
                            label: 'Driver',
                            options: [
                                { label: 'S3', value: 's3' },
                                { label: 'SFTP (Key)', value: 'sftp' },
                                { label: 'Local', value: 'local' },
                            ],
                        },
                        {
                            type: 'select',
                            identifier: 'status',
                            label: 'Status',
                            options: [
                                { label: 'Enabled', value: 'active' },
                                { label: 'Disabled', value: 'inactive' },
                            ],
                        },
                    ]}
                    emptyState={{
                        icon: HardDrive,
                        title: 'No backup destinations configured',
                        description: 'Add a Local, S3, or SSH-key SFTP destination to store encrypted database backups.',
                    }}
                    actions={{
                        create: {
                            type: 'route',
                            label: 'Add Destination',
                            action: destinationCreate.url(),
                        },
                        edit: {
                            enabled: true,
                            baseUrl: destinationsIndex.url(),
                        },
                        delete: {
                            enabled: true,
                            baseUrl: destinationsIndex.url(),
                            name: 'destination',
                            value: 'name',
                        },
                        additionalActions: [
                            {
                                type: 'command',
                                label: 'Test Connection',
                                icon: <PlugZap className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'beginning',
                                disabled: (row) => busyId === `test-${row.id}`,
                                action: (row) => void handleTest(row),
                            },
                            {
                                type: 'command',
                                label: 'Toggle Active',
                                icon: <Power className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'end',
                                action: (row) => handleToggle(row),
                            },
                        ],
                    }}
                />
            </div>
        </AppLayout>
    );
}
