import Heading from '@/components/heading';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
    AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import AppLayout from '@/layouts/app-layout';
import {
    clear as queueClear,
    flushFailed,
    index as queueIndex,
    pause as queuePause,
    ping as queuePing,
    recoverWorkflows,
    restart as queueRestart,
    resume as queueResume,
    retryAllFailed,
    retryFailed,
} from '@/routes/queue';
import { type BreadcrumbItem } from '@/types';
import { type PaginatedResponse } from '@/types/paginated-response';
import { type FailedJobRow, type QueueStatusSnapshot } from '@/types/queue';
import { Head, router, usePoll } from '@inertiajs/react';
import { format, formatDistanceToNow } from 'date-fns';
import {
    Activity,
    AlertTriangle,
    CheckCircle2,
    ChevronDown,
    Clock,
    Eye,
    Layers,
    Pause,
    Play,
    Radio,
    RefreshCw,
    RotateCcw,
    Server,
    Trash2,
    Wrench,
} from 'lucide-react';
import { useMemo, useState } from 'react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Administration', href: queueIndex.url() },
    { title: 'Queue', href: queueIndex.url() },
];

interface QueuePageProps {
    status: QueueStatusSnapshot;
    failedJobs: PaginatedResponse<FailedJobRow>;
    appEnv: string;
}

const SUPERVISOR_SNIPPET = `[program:mysql-dumper-worker]
process_name=%(program_name)s_%(process_num)02d
command=/app/mysql-dumper-go queue:work --concurrency=2
directory=/app
autostart=true
autorestart=true
stopasgroup=true
killasgroup=true
stopwaitsecs=3600
numprocs=1
redirect_stderr=true
stdout_logfile=/var/log/supervisor/mysql-dumper-worker.log`;

export default function QueueIndex({ status, failedJobs, appEnv }: QueuePageProps) {
    usePoll(5000, { only: ['status', 'failedJobs'] });

    const [busyAction, setBusyAction] = useState<string | null>(null);
    const [inspectJob, setInspectJob] = useState<FailedJobRow | null>(null);
    const [guideOpen, setGuideOpen] = useState(false);

    const runPost = (actionKey: string, url: string) => {
        setBusyAction(actionKey);
        router.post(
            url,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const runDelete = (actionKey: string, url: string) => {
        setBusyAction(actionKey);
        router.delete(url, {
            preserveScroll: true,
            onFinish: () => setBusyAction(null),
        });
    };

    const isLocal = appEnv.toLowerCase() === 'local';

    const oldestPendingWarning = useMemo(() => {
        if (!status.sizes.oldest_pending || status.sizes.pending === 0) return null;
        const ageMs = Date.now() - new Date(status.sizes.oldest_pending).getTime();
        if (ageMs > 2 * 60 * 1000) {
            return formatDistanceToNow(new Date(status.sizes.oldest_pending), { addSuffix: true });
        }
        return null;
    }, [status.sizes.oldest_pending, status.sizes.pending]);

    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'custom',
                name: 'name',
                label: 'Job',
                sortable: true,
                transform: (_value, row: FailedJobRow) => (
                    <div>
                        <div className="font-mono text-xs font-medium">{row.name}</div>
                        <div className="font-mono text-[11px] text-muted-foreground">{row.id}</div>
                    </div>
                ),
            },
            {
                type: 'custom',
                name: 'queue',
                label: 'Queue',
                sortable: true,
                hideOnMobile: true,
                transform: (_value, row: FailedJobRow) => (
                    <Badge variant="outline" className="font-mono text-xs">
                        {row.connection}:{row.queue}
                    </Badge>
                ),
            },
            {
                type: 'custom',
                name: 'error',
                label: 'Error',
                sortable: false,
                transform: (_value, row: FailedJobRow) => (
                    <p className="max-w-md truncate font-mono text-xs text-destructive" title={row.error}>
                        {row.error}
                    </p>
                ),
            },
            {
                type: 'text',
                name: 'failed_at',
                label: 'Failed At',
                sortable: true,
                className: 'text-xs text-muted-foreground whitespace-nowrap',
                transform: (value) => format(new Date(String(value)), 'dd LLL y HH:mm:ss'),
            },
        ];
        return createDynamicColumns<FailedJobRow>(configs);
    }, []);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Queue Status" />

            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <div className="space-y-1">
                        <Heading
                            title="Queue & Worker Status"
                            description="Monitor background job queues, backup workflows, failed jobs, and signal graceful worker restarts."
                        />
                        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                            <Badge variant="secondary" className="font-mono">
                                {status.connection}:{status.queue_name}
                            </Badge>
                            {!status.connection_ok ? (
                                <Badge variant="destructive" className="gap-1">
                                    <AlertTriangle className="h-3 w-3" />
                                    Connection Error
                                </Badge>
                            ) : status.paused ? (
                                <Badge
                                    variant="outline"
                                    className="gap-1 border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-300"
                                >
                                    <Pause className="h-3 w-3" />
                                    Paused
                                </Badge>
                            ) : (
                                <Badge
                                    variant="outline"
                                    className="gap-1 border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300"
                                >
                                    <CheckCircle2 className="h-3 w-3" />
                                    Connected
                                </Badge>
                            )}
                            <span>Auto-refreshes every 5s</span>
                            {status.last_restart_at && (
                                <span>
                                    · Last restart signal{' '}
                                    {formatDistanceToNow(new Date(status.last_restart_at), { addSuffix: true })}
                                </span>
                            )}
                        </div>
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            variant="outline"
                            size="sm"
                            disabled={busyAction !== null}
                            onClick={() => runPost('ping', queuePing.url())}
                        >
                            <Radio className="mr-1.5 h-4 w-4" />
                            Ping Worker
                        </Button>

                        {status.paused ? (
                            <Button
                                variant="outline"
                                size="sm"
                                disabled={busyAction !== null}
                                onClick={() => runPost('resume', queueResume.url())}
                            >
                                <Play className="mr-1.5 h-4 w-4" />
                                Resume Queue
                            </Button>
                        ) : (
                            <Button
                                variant="outline"
                                size="sm"
                                disabled={busyAction !== null}
                                onClick={() => runPost('pause', queuePause.url())}
                            >
                                <Pause className="mr-1.5 h-4 w-4" />
                                Pause Queue
                            </Button>
                        )}

                        <Button
                            variant="outline"
                            size="sm"
                            disabled={busyAction !== null}
                            onClick={() => runPost('recover', recoverWorkflows.url())}
                        >
                            <Wrench className="mr-1.5 h-4 w-4" />
                            Recover Workflows
                        </Button>

                        <AlertDialog>
                            <AlertDialogTrigger asChild>
                                <Button size="sm" disabled={busyAction !== null}>
                                    <RotateCcw className="mr-1.5 h-4 w-4" />
                                    Restart Workers
                                </Button>
                            </AlertDialogTrigger>
                            <AlertDialogContent>
                                <AlertDialogHeader>
                                    <AlertDialogTitle>Send graceful worker restart signal?</AlertDialogTitle>
                                    <AlertDialogDescription asChild>
                                        <div className="space-y-2 text-sm text-muted-foreground">
                                            <p>
                                                This broadcasts the <code>laravel:queue-restart</code> signal (identical
                                                to running <code>queue:restart</code>). Every running{' '}
                                                <code>queue:work</code> process will finish its current job and exit
                                                cleanly.
                                            </p>
                                            {isLocal ? (
                                                <p className="rounded-md border border-amber-200 bg-amber-50 p-2.5 text-xs text-amber-800 dark:border-amber-900/50 dark:bg-amber-950/30 dark:text-amber-300">
                                                    <strong>Local environment detected:</strong> if you started{' '}
                                                    <code>queue:work</code> manually without Supervisor, it will stop
                                                    after exiting and you will need to start it again.
                                                </p>
                                            ) : (
                                                <p>
                                                    In production under <strong>Supervisor</strong> (with{' '}
                                                    <code>autorestart=true</code>), new worker processes will respawn
                                                    automatically.
                                                </p>
                                            )}
                                        </div>
                                    </AlertDialogDescription>
                                </AlertDialogHeader>
                                <AlertDialogFooter>
                                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                                    <AlertDialogAction onClick={() => runPost('restart', queueRestart.url())}>
                                        Send Restart Signal
                                    </AlertDialogAction>
                                </AlertDialogFooter>
                            </AlertDialogContent>
                        </AlertDialog>
                    </div>
                </div>

                {!status.connection_ok && (
                    <Alert variant="destructive">
                        <AlertTriangle className="h-4 w-4" />
                        <AlertTitle>Queue connection unreachable</AlertTitle>
                        <AlertDescription className="font-mono text-xs">
                            {status.connection_error || 'Unable to connect to the configured queue backend.'}
                        </AlertDescription>
                    </Alert>
                )}

                {oldestPendingWarning && (
                    <Alert>
                        <AlertTriangle className="h-4 w-4" />
                        <AlertTitle>Pending jobs may be waiting on a worker</AlertTitle>
                        <AlertDescription>
                            The oldest pending job was queued {oldestPendingWarning}. Verify that{' '}
                            <code>queue:work</code> is running (or resume the queue if paused) and click{' '}
                            <strong>Ping Worker</strong> to verify responsiveness.
                        </AlertDescription>
                    </Alert>
                )}

                {/* Live Metric Cards */}
                <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Worker Heartbeat</CardTitle>
                            <Activity className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            {status.worker ? (
                                <>
                                    <div className="text-lg font-semibold">
                                        {formatDistanceToNow(new Date(status.worker.last_seen_at), {
                                            addSuffix: true,
                                        })}
                                    </div>
                                    <p className="mt-1 truncate font-mono text-xs text-muted-foreground">
                                        {status.worker.hostname} (PID {status.worker.pid})
                                    </p>
                                    {status.worker.last_ping_ms !== undefined && status.worker.last_ping_ms !== null && (
                                        <p className="mt-0.5 text-xs text-muted-foreground">
                                            Last ping: <span className="font-mono">{status.worker.last_ping_ms}ms</span>
                                        </p>
                                    )}
                                </>
                            ) : (
                                <>
                                    <div className="text-lg font-semibold text-muted-foreground">No signal yet</div>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        Click <strong>Ping Worker</strong> to verify a worker is alive.
                                    </p>
                                </>
                            )}
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Pending & Delayed</CardTitle>
                            <Clock className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">
                                {status.sizes.supported ? status.sizes.pending : '—'}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {status.sizes.supported
                                    ? `${status.sizes.delayed} delayed · ${status.sizes.total} total on queue`
                                    : 'Queue size inspection not supported by current driver'}
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Active & Workflows</CardTitle>
                            <Layers className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">
                                {status.sizes.reserved + status.workflows.running}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {status.sizes.reserved} reserved · {status.workflows.running} running ·{' '}
                                {status.workflows.overdue} overdue
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Failed Jobs</CardTitle>
                            <AlertTriangle
                                className={`h-4 w-4 ${
                                    status.failed_count > 0 ? 'text-destructive' : 'text-muted-foreground'
                                }`}
                            />
                        </CardHeader>
                        <CardContent>
                            <div
                                className={`text-2xl font-bold ${
                                    status.failed_count > 0 ? 'text-destructive' : ''
                                }`}
                            >
                                {status.failed_count}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {status.workflows.failed} failed workflow run(s)
                            </p>
                        </CardContent>
                    </Card>
                </div>

                {/* Failed Jobs DataTable */}
                <DataTable<FailedJobRow, unknown>
                    pageTitle="Failed Jobs"
                    pageSubtitle="Jobs that exhausted all retries. Inspect the error, retry individually, or flush resolved failures."
                    columns={columns}
                    data={failedJobs}
                    onlyProps={['failedJobs', 'status']}
                    enableSearch={true}
                    searchPlaceholder="Search job name, error, queue..."
                    scrollMode="page"
                    emptyState={{
                        icon: CheckCircle2,
                        title: 'No failed jobs',
                        description: 'All queued jobs completed cleanly.',
                    }}
                    toolbarExtra={
                        <div className="flex flex-wrap items-center gap-2">
                            {status.sizes.supported && status.sizes.pending > 0 && (
                                <AlertDialog>
                                    <AlertDialogTrigger asChild>
                                        <Button variant="outline" size="sm" disabled={busyAction !== null}>
                                            <Trash2 className="mr-1.5 h-3.5 w-3.5" />
                                            Clear Pending ({status.sizes.pending})
                                        </Button>
                                    </AlertDialogTrigger>
                                    <AlertDialogContent>
                                        <AlertDialogHeader>
                                            <AlertDialogTitle>Clear pending queue jobs?</AlertDialogTitle>
                                            <AlertDialogDescription>
                                                This permanently removes all {status.sizes.pending} pending jobs from{' '}
                                                <code>
                                                    {status.connection}:{status.queue_name}
                                                </code>
                                                . Active jobs are not interrupted.
                                            </AlertDialogDescription>
                                        </AlertDialogHeader>
                                        <AlertDialogFooter>
                                            <AlertDialogCancel>Cancel</AlertDialogCancel>
                                            <AlertDialogAction
                                                onClick={() => runPost('clear', queueClear.url())}
                                                className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                                            >
                                                Clear Queue
                                            </AlertDialogAction>
                                        </AlertDialogFooter>
                                    </AlertDialogContent>
                                </AlertDialog>
                            )}

                            {status.failed_count > 0 && (
                                <>
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        disabled={busyAction !== null}
                                        onClick={() => runPost('retry-all', retryAllFailed.url())}
                                    >
                                        <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
                                        Retry All
                                    </Button>

                                    <AlertDialog>
                                        <AlertDialogTrigger asChild>
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                className="text-destructive hover:text-destructive"
                                                disabled={busyAction !== null}
                                            >
                                                <Trash2 className="mr-1.5 h-3.5 w-3.5" />
                                                Flush All
                                            </Button>
                                        </AlertDialogTrigger>
                                        <AlertDialogContent>
                                            <AlertDialogHeader>
                                                <AlertDialogTitle>Flush all failed jobs?</AlertDialogTitle>
                                                <AlertDialogDescription>
                                                    Permanently delete all {status.failed_count} failed job records from
                                                    the database?
                                                </AlertDialogDescription>
                                            </AlertDialogHeader>
                                            <AlertDialogFooter>
                                                <AlertDialogCancel>Cancel</AlertDialogCancel>
                                                <AlertDialogAction
                                                    onClick={() => runDelete('flush', flushFailed.url())}
                                                    className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                                                >
                                                    Flush All
                                                </AlertDialogAction>
                                            </AlertDialogFooter>
                                        </AlertDialogContent>
                                    </AlertDialog>
                                </>
                            )}
                        </div>
                    }
                    rowClick={{
                        enabled: true,
                        action: 'function',
                        onClick: (row) => setInspectJob(row),
                        stopPropagation: true,
                        excludeClickOnColumns: ['actions'],
                    }}
                    actions={{
                        delete: {
                            enabled: true,
                            baseUrl: '/queue/failed',
                            name: 'failed job',
                            value: 'name',
                        },
                        additionalActions: [
                            {
                                type: 'command',
                                label: 'View Error',
                                icon: <Eye className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'beginning',
                                action: (row) => setInspectJob(row),
                            },
                            {
                                type: 'command',
                                label: 'Retry Job',
                                icon: <RefreshCw className="h-4 w-4" />,
                                placement: 'inline',
                                order: 'beginning',
                                action: (row) => runPost(`retry-${row.id}`, retryFailed.url(row.id)),
                            },
                        ],
                    }}
                />

                {/* Supervisor / Local Worker Guide */}
                <Collapsible open={guideOpen} onOpenChange={setGuideOpen}>
                    <Card>
                        <CollapsibleTrigger asChild>
                            <CardHeader className="cursor-pointer select-none">
                                <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2">
                                        <Server className="h-4 w-4 text-muted-foreground" />
                                        <div>
                                            <CardTitle className="text-sm">
                                                Worker Process Setup (Local & Production Supervisor)
                                            </CardTitle>
                                            <CardDescription className="text-xs">
                                                How <strong>Restart Workers</strong> integrates with Supervisor in
                                                production and <code>queue:work</code> locally
                                            </CardDescription>
                                        </div>
                                    </div>
                                    <ChevronDown
                                        className={`h-4 w-4 text-muted-foreground transition-transform ${
                                            guideOpen ? 'rotate-180' : ''
                                        }`}
                                    />
                                </div>
                            </CardHeader>
                        </CollapsibleTrigger>
                        <CollapsibleContent>
                            <CardContent className="space-y-4 border-t pt-4 text-sm">
                                <div>
                                    <p className="font-medium">Local development</p>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        Run <code>npm run dev</code> (starts server, queue worker, and Vite) or{' '}
                                        <code>go run . queue:work</code> directly. When you trigger{' '}
                                        <strong>Restart Workers</strong> locally, the worker finishes its active job and
                                        exits cleanly.
                                    </p>
                                </div>
                                <div>
                                    <p className="font-medium">Production (Supervisor)</p>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        Set <code>autorestart=true</code> and a generous <code>stopwaitsecs=3600</code>{' '}
                                        so long-running MySQL backups complete before Supervisor respawns the worker:
                                    </p>
                                    <pre className="mt-2 overflow-x-auto rounded-lg bg-muted p-3 font-mono text-xs">
                                        {SUPERVISOR_SNIPPET}
                                    </pre>
                                </div>
                            </CardContent>
                        </CollapsibleContent>
                    </Card>
                </Collapsible>
            </div>

            {/* Failed Job Error Detail Modal */}
            <Dialog open={Boolean(inspectJob)} onOpenChange={(open) => !open && setInspectJob(null)}>
                <DialogContent className="max-w-2xl">
                    <DialogHeader>
                        <DialogTitle className="font-mono text-base">{inspectJob?.name}</DialogTitle>
                        <DialogDescription>
                            Job ID: <code>{inspectJob?.id}</code> · Queue:{' '}
                            <code>
                                {inspectJob?.connection}:{inspectJob?.queue}
                            </code>
                        </DialogDescription>
                    </DialogHeader>
                    <div className="max-h-[60vh] overflow-y-auto rounded-md bg-muted p-4 font-mono text-xs whitespace-pre-wrap break-all text-destructive">
                        {inspectJob?.error}
                    </div>
                </DialogContent>
            </Dialog>
        </AppLayout>
    );
}
