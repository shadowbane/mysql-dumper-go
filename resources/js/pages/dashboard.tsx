import { BackupStatusBadge } from '@/components/backup-status-badge';
import Heading from '@/components/heading';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/app-layout';
import { dashboard } from '@/routes';
import { index as backupLogsIndex, show as backupLogShow } from '@/routes/backup-logs';
import { backup as backupDataSource, index as dataSourcesIndex } from '@/routes/data-sources';
import { type BreadcrumbItem } from '@/types';
import { type BackupLog, type DashboardStats, type DataSource } from '@/types/backup';
import { Head, Link, router, usePoll } from '@inertiajs/react';
import axios from 'axios';
import {
    AlertTriangle,
    ArrowUpRight,
    Database,
    HardDrive,
    History,
    Lock,
    Play,
} from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

const breadcrumbs: BreadcrumbItem[] = [
    {
        title: 'Dashboard',
        href: dashboard().url,
    },
];

interface DashboardProps {
    stats: DashboardStats;
    recentBackups: BackupLog[];
    activeDataSources: DataSource[];
}

export default function Dashboard({ stats, recentBackups, activeDataSources }: DashboardProps) {
    usePoll(10000, {
        only: ['stats', 'recentBackups', 'activeDataSources'],
    });

    const [triggering, setTriggering] = useState<string | null>(null);

    const handleTriggerBackup = async (ds: DataSource) => {
        setTriggering(ds.id);
        try {
            const res = await axios.post(backupDataSource(ds.id).url);
            toast.success(res.data.message || `Backup started for ${ds.name}`);
            router.reload({ only: ['stats', 'recentBackups', 'activeDataSources'] });
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : 'Failed to start backup';
            toast.error(msg);
        } finally {
            setTriggering(null);
        }
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Dashboard" />

            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading
                    title="Dashboard"
                    description="Overview of database backups, storage usage, and workflow health"
                />

                <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Data Sources</CardTitle>
                            <Database className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">{stats.totalDataSources.count}</div>
                            <p className="text-xs text-muted-foreground">
                                +{stats.totalDataSources.comparison} added this week
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Storage Used</CardTitle>
                            <HardDrive className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">{stats.storageUsed.count}</div>
                            <p className="text-xs text-muted-foreground">
                                {stats.storageUsed.comparison >= 0 ? '+' : ''}
                                {stats.storageUsed.comparison}% vs last month
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Backups This Month</CardTitle>
                            <History className="h-4 w-4 text-muted-foreground" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">{stats.backupsThisMonth.count}</div>
                            <p className="text-xs text-muted-foreground">
                                {stats.backupsThisMonth.comparison >= 0 ? '+' : ''}
                                {stats.backupsThisMonth.comparison}% vs last month
                            </p>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                            <CardTitle className="text-sm font-medium">Recent Failures</CardTitle>
                            <AlertTriangle className="h-4 w-4 text-destructive" />
                        </CardHeader>
                        <CardContent>
                            <div className="text-2xl font-bold">{stats.recentFailures.count}</div>
                            <p className="text-xs text-muted-foreground">Failed in the last 7 days</p>
                        </CardContent>
                    </Card>
                </div>

                <div className="grid gap-6 lg:grid-cols-3">
                    <Card className="lg:col-span-2">
                        <CardHeader className="flex flex-row items-center justify-between">
                            <div>
                                <CardTitle>Recent Backups</CardTitle>
                                <CardDescription>Latest backup workflow runs across your databases</CardDescription>
                            </div>
                            <Button variant="outline" size="sm" asChild>
                                <Link href={backupLogsIndex().url}>
                                    View all
                                    <ArrowUpRight className="ml-1 h-4 w-4" />
                                </Link>
                            </Button>
                        </CardHeader>
                        <CardContent>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Data Source</TableHead>
                                        <TableHead>Type</TableHead>
                                        <TableHead>Status</TableHead>
                                        <TableHead>Size</TableHead>
                                        <TableHead className="text-right">Created</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {recentBackups.length === 0 ? (
                                        <TableRow>
                                            <TableCell colSpan={5} className="text-center text-muted-foreground">
                                                No backups recorded yet.
                                            </TableCell>
                                        </TableRow>
                                    ) : (
                                        recentBackups.map((log) => (
                                            <TableRow key={log.id}>
                                                <TableCell className="font-medium">
                                                    <Link
                                                        href={backupLogShow(log.id).url}
                                                        className="inline-flex items-center gap-1.5 hover:underline"
                                                    >
                                                        {log.data_source?.name ?? log.data_source_id}
                                                        {log.locked && <Lock className="h-3.5 w-3.5 text-amber-500" />}
                                                    </Link>
                                                </TableCell>
                                                <TableCell>
                                                    <Badge variant="outline" className="capitalize">
                                                        {log.type}
                                                    </Badge>
                                                </TableCell>
                                                <TableCell>
                                                    <BackupStatusBadge status={log.status} />
                                                </TableCell>
                                                <TableCell>{log.human_size ?? '0 B'}</TableCell>
                                                <TableCell className="text-right text-sm text-muted-foreground">
                                                    {new Date(log.created_at).toLocaleString()}
                                                </TableCell>
                                            </TableRow>
                                        ))
                                    )}
                                </TableBody>
                            </Table>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader className="flex flex-row items-center justify-between">
                            <div>
                                <CardTitle>Active Sources</CardTitle>
                                <CardDescription>Quick backup trigger</CardDescription>
                            </div>
                            <Button variant="outline" size="sm" asChild>
                                <Link href={dataSourcesIndex().url}>Manage</Link>
                            </Button>
                        </CardHeader>
                        <CardContent className="space-y-3">
                            {activeDataSources.length === 0 ? (
                                <p className="text-sm text-muted-foreground">No active data sources configured.</p>
                            ) : (
                                activeDataSources.map((ds) => (
                                    <div
                                        key={ds.id}
                                        className="flex items-center justify-between gap-3 rounded-lg border p-3"
                                    >
                                        <div className="min-w-0">
                                            <p className="truncate font-medium">{ds.name}</p>
                                            <p className="truncate text-xs text-muted-foreground">{ds.host}</p>
                                            <div className="mt-1">
                                                <BackupStatusBadge status={ds.latest_backup_log?.status} />
                                            </div>
                                        </div>
                                        <Button
                                            size="sm"
                                            variant="secondary"
                                            disabled={triggering === ds.id}
                                            onClick={() => handleTriggerBackup(ds)}
                                        >
                                            <Play className="mr-1 h-3.5 w-3.5" />
                                            Run
                                        </Button>
                                    </div>
                                ))
                            )}
                        </CardContent>
                    </Card>
                </div>
            </div>
        </AppLayout>
    );
}
