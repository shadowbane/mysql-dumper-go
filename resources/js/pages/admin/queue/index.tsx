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
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import AppLayout from '@/layouts/app-layout';
import {
    cancelWorkflow,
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
    retryWorkflow,
} from '@/routes/queue';
import { type BreadcrumbItem } from '@/types';
import { type PaginatedResponse } from '@/types/paginated-response';
import { type FailedJobRow, type QueueStatusSnapshot, type WorkerHealth } from '@/types/queue';
import { Head, router, usePoll } from '@inertiajs/react';
import { format, formatDistanceStrict, formatDistanceToNow } from 'date-fns';
import {
    Activity,
    AlertTriangle,
    BarChart3,
    CheckCircle2,
    ChevronDown,
    Clock,
    Cpu,
    Eye,
    Gauge,
    Layers,
    Pause,
    Play,
    Radio,
    RefreshCw,
    RotateCcw,
    Server,
    Trash2,
    Workflow,
    Wrench,
    XCircle,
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

interface ErrorInspection {
    title: string;
    subtitle: string;
    error: string;
}

const SUPERVISOR_SNIPPET = `[program:mysql-dumper-worker-mail]
process_name=%(program_name)s_%(process_num)02d
command=/app/mysql-dumper-go queue:work --queue=mail,default --concurrency=2
directory=/app
autostart=true
autorestart=true
stopasgroup=true
killasgroup=true
stopwaitsecs=60
numprocs=1
redirect_stderr=true
stdout_logfile=/var/log/supervisor/mysql-dumper-worker-mail.log

[program:mysql-dumper-worker-backups]
process_name=%(program_name)s_%(process_num)02d
command=/app/mysql-dumper-go queue:work --queue=backups --concurrency=2
directory=/app
autostart=true
autorestart=true
stopasgroup=true
killasgroup=true
stopwaitsecs=3600
numprocs=1
redirect_stderr=true
stdout_logfile=/var/log/supervisor/mysql-dumper-worker-backups.log`;

function formatDuration(ms: number | null | undefined): string {
    if (ms === null || ms === undefined || Number.isNaN(ms)) return '—';
    if (ms < 1000) return `${ms}ms`;
    const seconds = ms / 1000;
    if (seconds < 60) return `${seconds.toFixed(seconds < 10 ? 2 : 1)}s`;
    const mins = Math.floor(seconds / 60);
    const remSec = Math.round(seconds % 60);
    return `${mins}m ${remSec}s`;
}

function formatRelativeToCheckedAt(iso: string, checkedAtIso: string): string {
    const target = new Date(iso);
    const base = new Date(checkedAtIso);
    if (Number.isNaN(target.getTime()) || Number.isNaN(base.getTime())) return '—';
    if (Math.abs(base.getTime() - target.getTime()) < 5000) {
        return 'just now';
    }
    return formatDistanceStrict(target, base, { addSuffix: true });
}

function shortJobName(name: string): string {
    if (!name) return 'Unknown';
    const parts = name.split('.');
    return parts[parts.length - 1] || name;
}

function healthBadge(health: WorkerHealth) {
    switch (health) {
        case 'active':
            return (
                <Badge
                    variant="outline"
                    className="gap-1 border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300"
                >
                    <CheckCircle2 className="h-3 w-3" />
                    Active
                </Badge>
            );
        case 'stale':
            return (
                <Badge
                    variant="outline"
                    className="gap-1 border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-300"
                >
                    <AlertTriangle className="h-3 w-3" />
                    Stale
                </Badge>
            );
        case 'paused':
            return (
                <Badge
                    variant="outline"
                    className="gap-1 border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-300"
                >
                    <Pause className="h-3 w-3" />
                    Paused
                </Badge>
            );
        default:
            return (
                <Badge variant="secondary" className="gap-1">
                    No signal
                </Badge>
            );
    }
}

function statusBadge(status: string) {
    const s = status.toLowerCase();
    if (s === 'succeeded' || s === 'completed') {
        return (
            <Badge
                variant="outline"
                className="border-emerald-300 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300"
            >
                {status}
            </Badge>
        );
    }
    if (s === 'failed') {
        return <Badge variant="destructive">{status}</Badge>;
    }
    if (s === 'running' || s === 'pending' || s === 'retrying' || s === 'released' || s === 'waiting') {
        return (
            <Badge
                variant="outline"
                className="border-amber-300 bg-amber-50 text-amber-800 dark:border-amber-800 dark:bg-amber-950/30 dark:text-amber-300"
            >
                {status}
            </Badge>
        );
    }
    return <Badge variant="secondary">{status}</Badge>;
}

export default function QueueIndex({ status, failedJobs, appEnv }: QueuePageProps) {
    usePoll(5000, { only: ['status', 'failedJobs'] });

    const [busyAction, setBusyAction] = useState<string | null>(null);
    const [inspectError, setInspectError] = useState<ErrorInspection | null>(null);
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
    const heartbeatMinutes = Math.max(1, Math.round((status.heartbeat_interval_seconds || 300) / 60));

    const oldestPendingWarning = useMemo(() => {
        if (!status.sizes.oldest_pending || status.sizes.pending === 0) return null;
        const ageMs = Date.now() - new Date(status.sizes.oldest_pending).getTime();
        if (ageMs > 2 * 60 * 1000) {
            return formatDistanceToNow(new Date(status.sizes.oldest_pending), { addSuffix: true });
        }
        return null;
    }, [status.sizes.oldest_pending, status.sizes.pending]);

    const throughputStats = useMemo(() => {
        const points = status.metrics?.throughput ?? [];
        let maxProcessed = 1;
        for (const p of points) {
            if (p.processed > maxProcessed) maxProcessed = p.processed;
        }
        return { points, maxProcessed };
    }, [status.metrics?.throughput]);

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

    const tabTriggerClass =
        'shrink-0 gap-1.5 rounded-md border-b-2 border-b-transparent px-3 data-[state=active]:border-b-primary';

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Queue Status" />

            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <div className="space-y-1">
                        <Heading
                            title="Queue & Worker Status"
                            description="Monitor background job queues, worker throughput, backup workflows, failed jobs, and signal graceful worker restarts."
                        />
                        <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                            <Badge variant="secondary" className="font-mono">
                                {status.connection}
                            </Badge>
                            {status.queues?.map((q) => (
                                <Badge key={q.name} variant="outline" className="font-mono">
                                    {q.name}
                                </Badge>
                            ))}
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
                            <span>Live view (5s) · Idle heartbeat every {heartbeatMinutes}m</span>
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

                {status.worker_health === 'stale' && status.worker && (
                    <Alert>
                        <AlertTriangle className="h-4 w-4" />
                        <AlertTitle>Worker heartbeat is stale</AlertTitle>
                        <AlertDescription>
                            Last worker activity was{' '}
                            {formatRelativeToCheckedAt(status.worker.last_seen_at, status.checked_at)}. Ensure{' '}
                            <code>queue:work</code> and <code>schedule:work</code> are running, or click{' '}
                            <strong>Ping Worker</strong> to test responsiveness.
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
                            {healthBadge(status.worker_health)}
                        </CardHeader>
                        <CardContent>
                            {status.worker ? (
                                <>
                                    <div
                                        className="text-lg font-semibold"
                                        title={format(new Date(status.worker.last_seen_at), 'dd LLL y HH:mm:ss')}
                                    >
                                        {formatRelativeToCheckedAt(status.worker.last_seen_at, status.checked_at)}
                                    </div>
                                    <p className="mt-1 truncate font-mono text-xs text-muted-foreground">
                                        {status.worker.hostname} (PID {status.worker.pid})
                                        {status.workers.length > 1 ? ` +${status.workers.length - 1} more` : ''}
                                    </p>
                                    <div className="mt-1 flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
                                        {status.worker.last_ping_ms !== undefined &&
                                            status.worker.last_ping_ms !== null && (
                                                <span>
                                                    Ping:{' '}
                                                    <span className="font-mono">{status.worker.last_ping_ms}ms</span>
                                                </span>
                                            )}
                                        {status.worker.last_job_name && (
                                            <span className="truncate font-mono" title={status.worker.last_job_name}>
                                                Last: {shortJobName(status.worker.last_job_name)}
                                            </span>
                                        )}
                                    </div>
                                </>
                            ) : (
                                <>
                                    <div className="text-lg font-semibold text-muted-foreground">No signal yet</div>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        Click <strong>Ping Worker</strong> or wait up to {heartbeatMinutes}m for the
                                        scheduled probe.
                                    </p>
                                </>
                            )}
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Throughput (Past Hour)</CardTitle>
                            <Gauge className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">{status.metrics?.jobs_past_hour ?? 0}</div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {(status.metrics?.jobs_per_minute ?? 0).toFixed(2)}/min · Avg{' '}
                                {formatDuration(status.metrics?.avg_runtime_ms)}
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Pending &amp; Workflows</CardTitle>
                            <Layers className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">
                                {status.sizes.supported ? status.sizes.pending : status.workflows.running}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {status.sizes.supported
                                    ? `${status.sizes.delayed} delayed · ${status.sizes.reserved} reserved · ${status.workflows.running} running`
                                    : `${status.workflows.running} running · ${status.workflows.overdue} overdue`}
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
                            <div className={`text-2xl font-bold ${status.failed_count > 0 ? 'text-destructive' : ''}`}>
                                {status.failed_count}
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                                {status.metrics?.failed_past_hour ?? 0} failed past hour · {status.workflows.failed}{' '}
                                failed workflow(s)
                            </p>
                        </CardContent>
                    </Card>
                </div>

                {/* Per-Queue Workload Cards (Mail & Backups) */}
                {status.queues && status.queues.length > 0 && (
                    <div className="grid gap-4 md:grid-cols-2">
                        {status.queues.map((q) => (
                            <Card key={q.name}>
                                <CardHeader className="flex flex-row items-start justify-between space-y-0 pb-3">
                                    <div className="space-y-1">
                                        <div className="flex items-center gap-2">
                                            <CardTitle className="text-sm font-medium">{q.label} Queue</CardTitle>
                                            <Badge variant="secondary" className="font-mono text-[11px]">
                                                {status.connection}:{q.name}
                                            </Badge>
                                        </div>
                                        <CardDescription className="text-xs">{q.description}</CardDescription>
                                    </div>
                                    {healthBadge(q.health)}
                                </CardHeader>
                                <CardContent className="space-y-3">
                                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                                        <div className="flex flex-wrap items-center gap-3 text-muted-foreground">
                                            <span>
                                                Pending:{' '}
                                                <strong className="font-mono text-foreground">
                                                    {q.sizes.supported ? q.sizes.pending : '—'}
                                                </strong>
                                            </span>
                                            <span>
                                                Delayed:{' '}
                                                <strong className="font-mono text-foreground">
                                                    {q.sizes.supported ? q.sizes.delayed : '—'}
                                                </strong>
                                            </span>
                                            <span>
                                                Reserved:{' '}
                                                <strong className="font-mono text-foreground">
                                                    {q.sizes.supported ? q.sizes.reserved : '—'}
                                                </strong>
                                            </span>
                                        </div>
                                        <div className="text-muted-foreground">
                                            {q.last_seen_at ? (
                                                <span title={format(new Date(q.last_seen_at), 'dd LLL y HH:mm:ss')}>
                                                    Seen {formatRelativeToCheckedAt(q.last_seen_at, status.checked_at)}
                                                    {q.last_ping_ms !== undefined && q.last_ping_ms !== null
                                                        ? ` · ${q.last_ping_ms}ms`
                                                        : ''}
                                                </span>
                                            ) : (
                                                <span>No signal yet</span>
                                            )}
                                        </div>
                                    </div>

                                    <div className="flex flex-wrap items-center gap-2">
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            disabled={busyAction !== null}
                                            onClick={() =>
                                                runPost(`ping-${q.name}`, `${queuePing.url()}?queue=${q.name}`)
                                            }
                                        >
                                            <Radio className="mr-1.5 h-3.5 w-3.5" />
                                            Ping
                                        </Button>

                                        {q.paused ? (
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                disabled={busyAction !== null}
                                                onClick={() =>
                                                    runPost(`resume-${q.name}`, `${queueResume.url()}?queue=${q.name}`)
                                                }
                                            >
                                                <Play className="mr-1.5 h-3.5 w-3.5" />
                                                Resume
                                            </Button>
                                        ) : (
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                disabled={busyAction !== null}
                                                onClick={() =>
                                                    runPost(`pause-${q.name}`, `${queuePause.url()}?queue=${q.name}`)
                                                }
                                            >
                                                <Pause className="mr-1.5 h-3.5 w-3.5" />
                                                Pause
                                            </Button>
                                        )}

                                        {q.sizes.supported && q.sizes.pending > 0 && (
                                            <AlertDialog>
                                                <AlertDialogTrigger asChild>
                                                    <Button
                                                        variant="outline"
                                                        size="sm"
                                                        className="text-destructive hover:text-destructive"
                                                        disabled={busyAction !== null}
                                                    >
                                                        <Trash2 className="mr-1.5 h-3.5 w-3.5" />
                                                        Clear ({q.sizes.pending})
                                                    </Button>
                                                </AlertDialogTrigger>
                                                <AlertDialogContent>
                                                    <AlertDialogHeader>
                                                        <AlertDialogTitle>
                                                            Clear pending jobs on {q.name}?
                                                        </AlertDialogTitle>
                                                        <AlertDialogDescription>
                                                            This permanently removes all {q.sizes.pending} pending jobs
                                                            from{' '}
                                                            <code>
                                                                {status.connection}:{q.name}
                                                            </code>
                                                            . Active jobs are not interrupted.
                                                        </AlertDialogDescription>
                                                    </AlertDialogHeader>
                                                    <AlertDialogFooter>
                                                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                                                        <AlertDialogAction
                                                            onClick={() =>
                                                                runPost(
                                                                    `clear-${q.name}`,
                                                                    `${queueClear.url()}?queue=${q.name}`,
                                                                )
                                                            }
                                                            className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                                                        >
                                                            Clear {q.name}
                                                        </AlertDialogAction>
                                                    </AlertDialogFooter>
                                                </AlertDialogContent>
                                            </AlertDialog>
                                        )}
                                    </div>
                                </CardContent>
                            </Card>
                        ))}
                    </div>
                )}

                {/* Horizon Throughput & Workers Row */}
                <div className="grid gap-4 lg:grid-cols-5">
                    <Card className="lg:col-span-3">
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-3">
                            <div>
                                <CardTitle className="text-sm font-medium">Hourly Throughput</CardTitle>
                                <CardDescription className="text-xs">
                                    Jobs processed per minute over the last 60 minutes (excludes heartbeat probes)
                                </CardDescription>
                            </div>
                            <BarChart3 className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="flex h-28 items-end gap-[2px] rounded-md border bg-muted/20 p-2">
                                {throughputStats.points.map((pt) => {
                                    const total = pt.processed;
                                    const heightPct =
                                        total > 0
                                            ? Math.max(8, Math.round((total / throughputStats.maxProcessed) * 100))
                                            : 4;
                                    const failedPct = total > 0 ? Math.round((pt.failed / total) * 100) : 0;
                                    const timeLabel = format(new Date(pt.minute), 'HH:mm');
                                    const tooltip = `${timeLabel} — ${pt.processed} processed${pt.failed > 0 ? `, ${pt.failed} failed` : ''}`;

                                    return (
                                        <div
                                            key={pt.minute}
                                            title={tooltip}
                                            className="flex h-full flex-1 flex-col justify-end"
                                        >
                                            <div
                                                className={`w-full overflow-hidden rounded-t-[2px] transition-all ${
                                                    total === 0
                                                        ? 'bg-muted-foreground/15'
                                                        : 'bg-emerald-500/80 dark:bg-emerald-400/80'
                                                }`}
                                                style={{ height: `${heightPct}%` }}
                                            >
                                                {failedPct > 0 && (
                                                    <div
                                                        className="w-full bg-destructive"
                                                        style={{ height: `${failedPct}%` }}
                                                    />
                                                )}
                                            </div>
                                        </div>
                                    );
                                })}
                            </div>
                            <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                                <span>60m ago</span>
                                <div className="flex items-center gap-3">
                                    <span className="inline-flex items-center gap-1">
                                        <span className="h-2 w-2 rounded-xs bg-emerald-500/80" />
                                        Processed
                                    </span>
                                    <span className="inline-flex items-center gap-1">
                                        <span className="h-2 w-2 rounded-xs bg-destructive" />
                                        Failed
                                    </span>
                                    <span>Max runtime: {formatDuration(status.metrics?.max_runtime_ms)}</span>
                                </div>
                                <span>Now</span>
                            </div>
                        </CardContent>
                    </Card>

                    <Card className="lg:col-span-2">
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-3">
                            <div>
                                <CardTitle className="text-sm font-medium">Worker Processes</CardTitle>
                                <CardDescription className="text-xs">
                                    Active &amp; recently seen worker PIDs
                                </CardDescription>
                            </div>
                            <Cpu className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            {status.workers.length === 0 ? (
                                <div className="flex h-28 flex-col items-center justify-center rounded-md border border-dashed text-center text-xs text-muted-foreground">
                                    <p>No worker processes recorded yet.</p>
                                    <p className="mt-1">
                                        Click <strong>Ping Worker</strong> to register the active worker.
                                    </p>
                                </div>
                            ) : (
                                <div className="max-h-36 space-y-2 overflow-y-auto pr-1">
                                    {status.workers.map((w) => {
                                        const ageMs =
                                            new Date(status.checked_at).getTime() - new Date(w.last_seen_at).getTime();
                                        const isActive = !status.paused && ageMs <= 7 * 60 * 1000;
                                        return (
                                            <div
                                                key={`${w.hostname}:${w.pid}`}
                                                className="flex items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-xs"
                                            >
                                                <div className="min-w-0">
                                                    <div className="truncate font-mono font-medium">
                                                        {w.hostname}{' '}
                                                        <span className="text-muted-foreground">(PID {w.pid})</span>
                                                    </div>
                                                    {w.queues && w.queues.length > 0 && (
                                                        <div className="mt-1 flex flex-wrap gap-1">
                                                            {w.queues.map((qName) => (
                                                                <Badge
                                                                    key={qName}
                                                                    variant="secondary"
                                                                    className="px-1.5 py-0 font-mono text-[10px]"
                                                                >
                                                                    {qName}
                                                                </Badge>
                                                            ))}
                                                        </div>
                                                    )}
                                                    <div className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[11px] text-muted-foreground">
                                                        <span>
                                                            {formatRelativeToCheckedAt(
                                                                w.last_seen_at,
                                                                status.checked_at,
                                                            )}
                                                        </span>
                                                        <span>· {w.go_version}</span>
                                                        {w.last_ping_ms !== undefined && w.last_ping_ms !== null && (
                                                            <span>· {w.last_ping_ms}ms</span>
                                                        )}
                                                    </div>
                                                </div>
                                                {status.paused ? (
                                                    <Badge variant="outline" className="shrink-0 text-[11px]">
                                                        Paused
                                                    </Badge>
                                                ) : isActive ? (
                                                    <Badge
                                                        variant="outline"
                                                        className="shrink-0 border-emerald-300 bg-emerald-50 text-[11px] text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/30 dark:text-emerald-300"
                                                    >
                                                        Active
                                                    </Badge>
                                                ) : (
                                                    <Badge variant="secondary" className="shrink-0 text-[11px]">
                                                        Stale
                                                    </Badge>
                                                )}
                                            </div>
                                        );
                                    })}
                                </div>
                            )}
                        </CardContent>
                    </Card>
                </div>

                {/* Horizon Tabbed Workload Inspector */}
                <Tabs defaultValue="recent" className="space-y-4">
                    <div className="overflow-x-auto pb-1">
                        <TabsList aria-label="Queue workload views" className="w-max">
                            <TabsTrigger value="recent" className={tabTriggerClass}>
                                <Activity className="h-3.5 w-3.5" />
                                Recent Jobs
                                <Badge variant="secondary" className="ml-1 px-1.5 py-0 text-[10px]">
                                    {status.recent_jobs?.length ?? 0}
                                </Badge>
                            </TabsTrigger>
                            <TabsTrigger value="workflows" className={tabTriggerClass}>
                                <Workflow className="h-3.5 w-3.5" />
                                Workflows
                                <Badge variant="secondary" className="ml-1 px-1.5 py-0 text-[10px]">
                                    {status.recent_workflows?.length ?? 0}
                                </Badge>
                            </TabsTrigger>
                            <TabsTrigger value="failed" className={tabTriggerClass}>
                                <AlertTriangle className="h-3.5 w-3.5" />
                                Failed Jobs
                                {status.failed_count > 0 ? (
                                    <Badge variant="destructive" className="ml-1 px-1.5 py-0 text-[10px]">
                                        {status.failed_count}
                                    </Badge>
                                ) : (
                                    <Badge variant="secondary" className="ml-1 px-1.5 py-0 text-[10px]">
                                        0
                                    </Badge>
                                )}
                            </TabsTrigger>
                            <TabsTrigger value="metrics" className={tabTriggerClass}>
                                <Clock className="h-3.5 w-3.5" />
                                Job Metrics
                                <Badge variant="secondary" className="ml-1 px-1.5 py-0 text-[10px]">
                                    {status.metrics?.job_metrics?.length ?? 0}
                                </Badge>
                            </TabsTrigger>
                        </TabsList>
                    </div>

                    <TabsContent value="recent">
                        <Card>
                            <CardHeader>
                                <CardTitle className="text-base">Recent Jobs</CardTitle>
                                <CardDescription className="text-xs">
                                    Latest 50 processed jobs with runtime and worker details.
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                {!status.recent_jobs || status.recent_jobs.length === 0 ? (
                                    <div className="rounded-md border border-dashed py-10 text-center text-sm text-muted-foreground">
                                        No background jobs recorded yet in this window.
                                    </div>
                                ) : (
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>Job</TableHead>
                                                <TableHead>Queue</TableHead>
                                                <TableHead>Status</TableHead>
                                                <TableHead>Attempt</TableHead>
                                                <TableHead>Runtime</TableHead>
                                                <TableHead>Worker</TableHead>
                                                <TableHead>Finished</TableHead>
                                                <TableHead className="text-right">Details</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {status.recent_jobs.map((job) => (
                                                <TableRow
                                                    key={`${job.id}-${job.attempt}-${job.finished_at}`}
                                                    className={job.error ? 'cursor-pointer' : undefined}
                                                    onClick={() =>
                                                        job.error &&
                                                        setInspectError({
                                                            title: job.name,
                                                            subtitle: `Job ID: ${job.id} · Queue: ${job.connection}:${job.queue}`,
                                                            error: job.error,
                                                        })
                                                    }
                                                >
                                                    <TableCell>
                                                        <div className="font-mono text-xs font-medium">{job.name}</div>
                                                        <div className="font-mono text-[11px] text-muted-foreground">
                                                            {job.id}
                                                        </div>
                                                    </TableCell>
                                                    <TableCell>
                                                        <Badge variant="outline" className="font-mono text-xs">
                                                            {job.connection}:{job.queue}
                                                        </Badge>
                                                    </TableCell>
                                                    <TableCell>{statusBadge(job.status)}</TableCell>
                                                    <TableCell className="font-mono text-xs">#{job.attempt}</TableCell>
                                                    <TableCell className="font-mono text-xs">
                                                        {formatDuration(job.duration_ms)}
                                                    </TableCell>
                                                    <TableCell className="font-mono text-xs text-muted-foreground">
                                                        {job.hostname} ({job.pid})
                                                    </TableCell>
                                                    <TableCell
                                                        className="text-xs text-muted-foreground"
                                                        title={format(new Date(job.finished_at), 'dd LLL y HH:mm:ss')}
                                                    >
                                                        {formatRelativeToCheckedAt(job.finished_at, status.checked_at)}
                                                    </TableCell>
                                                    <TableCell className="text-right">
                                                        {job.error ? (
                                                            <Button
                                                                variant="ghost"
                                                                size="sm"
                                                                onClick={(e) => {
                                                                    e.stopPropagation();
                                                                    setInspectError({
                                                                        title: job.name,
                                                                        subtitle: `Job ID: ${job.id} · Queue: ${job.connection}:${job.queue}`,
                                                                        error: job.error || '',
                                                                    });
                                                                }}
                                                            >
                                                                <Eye className="h-4 w-4" />
                                                            </Button>
                                                        ) : (
                                                            <span className="text-xs text-muted-foreground">—</span>
                                                        )}
                                                    </TableCell>
                                                </TableRow>
                                            ))}
                                        </TableBody>
                                    </Table>
                                )}
                            </CardContent>
                        </Card>
                    </TabsContent>

                    <TabsContent value="workflows">
                        <Card>
                            <CardHeader>
                                <CardTitle className="text-base">Recent Workflow Runs</CardTitle>
                                <CardDescription className="text-xs">
                                    Durable workflow runs (such as <code>RunBackup</code>). Retry failed runs or cancel
                                    in-flight ones.
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                {!status.recent_workflows || status.recent_workflows.length === 0 ? (
                                    <div className="rounded-md border border-dashed py-10 text-center text-sm text-muted-foreground">
                                        No workflow runs found.
                                    </div>
                                ) : (
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>Workflow</TableHead>
                                                <TableHead>Status</TableHead>
                                                <TableHead>Duration</TableHead>
                                                <TableHead>Started</TableHead>
                                                <TableHead>Next Wake / Finished</TableHead>
                                                <TableHead className="text-right">Actions</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {status.recent_workflows.map((wf) => {
                                                const isActive =
                                                    wf.status === 'pending' ||
                                                    wf.status === 'running' ||
                                                    wf.status === 'waiting';
                                                return (
                                                    <TableRow key={wf.id}>
                                                        <TableCell>
                                                            <div className="font-mono text-xs font-medium">
                                                                {wf.workflow}
                                                            </div>
                                                            <div className="font-mono text-[11px] text-muted-foreground">
                                                                {wf.id}
                                                            </div>
                                                        </TableCell>
                                                        <TableCell>{statusBadge(wf.status)}</TableCell>
                                                        <TableCell className="font-mono text-xs">
                                                            {formatDuration(wf.duration_ms)}
                                                        </TableCell>
                                                        <TableCell
                                                            className="text-xs text-muted-foreground"
                                                            title={format(new Date(wf.created_at), 'dd LLL y HH:mm:ss')}
                                                        >
                                                            {formatRelativeToCheckedAt(
                                                                wf.created_at,
                                                                status.checked_at,
                                                            )}
                                                        </TableCell>
                                                        <TableCell className="text-xs text-muted-foreground">
                                                            {wf.finished_at
                                                                ? formatRelativeToCheckedAt(
                                                                      wf.finished_at,
                                                                      status.checked_at,
                                                                  )
                                                                : wf.wake_at
                                                                  ? `wakes ${formatRelativeToCheckedAt(wf.wake_at, status.checked_at)}`
                                                                  : '—'}
                                                        </TableCell>
                                                        <TableCell className="text-right">
                                                            <div className="flex items-center justify-end gap-1">
                                                                {wf.error && (
                                                                    <Button
                                                                        variant="ghost"
                                                                        size="sm"
                                                                        title="View error"
                                                                        onClick={() =>
                                                                            setInspectError({
                                                                                title: wf.workflow,
                                                                                subtitle: `Workflow Run ID: ${wf.id}`,
                                                                                error: wf.error || '',
                                                                            })
                                                                        }
                                                                    >
                                                                        <Eye className="h-4 w-4" />
                                                                    </Button>
                                                                )}
                                                                {wf.status === 'failed' && (
                                                                    <Button
                                                                        variant="outline"
                                                                        size="sm"
                                                                        disabled={busyAction !== null}
                                                                        onClick={() =>
                                                                            runPost(
                                                                                `wf-retry-${wf.id}`,
                                                                                retryWorkflow.url(wf.id),
                                                                            )
                                                                        }
                                                                    >
                                                                        <RefreshCw className="mr-1 h-3.5 w-3.5" />
                                                                        Retry
                                                                    </Button>
                                                                )}
                                                                {isActive && (
                                                                    <Button
                                                                        variant="outline"
                                                                        size="sm"
                                                                        className="text-destructive hover:text-destructive"
                                                                        disabled={busyAction !== null}
                                                                        onClick={() =>
                                                                            runPost(
                                                                                `wf-cancel-${wf.id}`,
                                                                                cancelWorkflow.url(wf.id),
                                                                            )
                                                                        }
                                                                    >
                                                                        <XCircle className="mr-1 h-3.5 w-3.5" />
                                                                        Cancel
                                                                    </Button>
                                                                )}
                                                            </div>
                                                        </TableCell>
                                                    </TableRow>
                                                );
                                            })}
                                        </TableBody>
                                    </Table>
                                )}
                            </CardContent>
                        </Card>
                    </TabsContent>

                    <TabsContent value="failed">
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
                                                        This permanently removes all {status.sizes.pending} pending jobs
                                                        from{' '}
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
                                                            Permanently delete all {status.failed_count} failed job
                                                            records from the database?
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
                                onClick: (row) =>
                                    setInspectError({
                                        title: row.name,
                                        subtitle: `Job ID: ${row.id} · Queue: ${row.connection}:${row.queue}`,
                                        error: row.error,
                                    }),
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
                                        action: (row) =>
                                            setInspectError({
                                                title: row.name,
                                                subtitle: `Job ID: ${row.id} · Queue: ${row.connection}:${row.queue}`,
                                                error: row.error,
                                            }),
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
                    </TabsContent>

                    <TabsContent value="metrics">
                        <Card>
                            <CardHeader>
                                <CardTitle className="text-base">Job Performance Metrics</CardTitle>
                                <CardDescription className="text-xs">
                                    Aggregated counts and execution times per job type (last 24h cache window).
                                </CardDescription>
                            </CardHeader>
                            <CardContent>
                                {!status.metrics?.job_metrics || status.metrics.job_metrics.length === 0 ? (
                                    <div className="rounded-md border border-dashed py-10 text-center text-sm text-muted-foreground">
                                        No job metrics collected yet.
                                    </div>
                                ) : (
                                    <Table>
                                        <TableHeader>
                                            <TableRow>
                                                <TableHead>Job Type</TableHead>
                                                <TableHead>Processed</TableHead>
                                                <TableHead>Failed</TableHead>
                                                <TableHead>Avg Runtime</TableHead>
                                                <TableHead>Max Runtime</TableHead>
                                                <TableHead>Last Run</TableHead>
                                            </TableRow>
                                        </TableHeader>
                                        <TableBody>
                                            {status.metrics.job_metrics.map((jm) => (
                                                <TableRow key={jm.name}>
                                                    <TableCell className="font-mono text-xs font-medium">
                                                        {jm.name}
                                                    </TableCell>
                                                    <TableCell className="font-mono text-xs">{jm.processed}</TableCell>
                                                    <TableCell className="font-mono text-xs">
                                                        <span className={jm.failed > 0 ? 'text-destructive' : ''}>
                                                            {jm.failed}
                                                        </span>
                                                    </TableCell>
                                                    <TableCell className="font-mono text-xs">
                                                        {formatDuration(jm.avg_runtime_ms)}
                                                    </TableCell>
                                                    <TableCell className="font-mono text-xs">
                                                        {formatDuration(jm.max_runtime_ms)}
                                                    </TableCell>
                                                    <TableCell
                                                        className="text-xs text-muted-foreground"
                                                        title={format(new Date(jm.last_run_at), 'dd LLL y HH:mm:ss')}
                                                    >
                                                        {formatRelativeToCheckedAt(jm.last_run_at, status.checked_at)}
                                                    </TableCell>
                                                </TableRow>
                                            ))}
                                        </TableBody>
                                    </Table>
                                )}
                            </CardContent>
                        </Card>
                    </TabsContent>
                </Tabs>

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
                                                Worker Process Setup (Local &amp; Production Supervisor)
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
                                        Run <code>npm run dev</code> (starts server, Vite, and a combined{' '}
                                        <code>queue:work --queue=mail,backups,default</code> worker) or run dedicated{' '}
                                        <code>go run . queue:work --queue=mail,default</code> and{' '}
                                        <code>go run . queue:work --queue=backups</code> processes.
                                    </p>
                                </div>
                                <div>
                                    <p className="font-medium">Production (Supervisor)</p>
                                    <p className="mt-1 text-xs text-muted-foreground">
                                        Run separate <code>mail</code> and <code>backups</code> Supervisor workers so
                                        long-running MySQL dumps never delay login token emails:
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

            {/* Error Detail Modal (Failed Jobs, Recent Jobs, Workflows) */}
            <Dialog open={Boolean(inspectError)} onOpenChange={(open) => !open && setInspectError(null)}>
                <DialogContent className="max-w-2xl">
                    <DialogHeader>
                        <DialogTitle className="font-mono text-base">{inspectError?.title}</DialogTitle>
                        <DialogDescription className="font-mono text-xs">{inspectError?.subtitle}</DialogDescription>
                    </DialogHeader>
                    <div className="max-h-[60vh] overflow-y-auto rounded-md bg-muted p-4 font-mono text-xs whitespace-pre-wrap break-all text-destructive">
                        {inspectError?.error}
                    </div>
                </DialogContent>
            </Dialog>
        </AppLayout>
    );
}
