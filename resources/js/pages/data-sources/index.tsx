import { BackupStatusBadge } from '@/components/backup-status-badge';
import Heading from '@/components/heading';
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
import { Input } from '@/components/ui/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/app-layout';
import {
    backup as backupDataSource,
    create as dataSourceCreate,
    destroy as dataSourceDestroy,
    edit as dataSourceEdit,
    index as dataSourcesIndex,
    testConnection,
} from '@/routes/data-sources';
import { type BreadcrumbItem, type SharedData } from '@/types';
import { type DataSource } from '@/types/backup';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head, Link, router, usePage } from '@inertiajs/react';
import axios from 'axios';
import { Loader2, Pencil, Play, PlugZap, Plus, Search, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Data Sources', href: dataSourcesIndex().url },
];

interface IndexProps {
    dataSources: PaginatedResponse<DataSource>;
    filters?: Record<string, string>;
}

export default function DataSourcesIndex({ dataSources, filters = {} }: IndexProps) {
    const { auth } = usePage<SharedData>().props;
    const isAdmin = Boolean(auth.user?.is_administrator);
    const [search, setSearch] = useState(filters.search ?? '');
    const [busyId, setBusyId] = useState<string | null>(null);

    const applyFilter = (patch: Record<string, string>) => {
        router.get(
            dataSourcesIndex.url(),
            { ...filters, search, ...patch, page: 1 },
            { preserveState: true, replace: true },
        );
    };

    const handleBackup = async (ds: DataSource) => {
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
    };

    const handleTest = async (ds: DataSource) => {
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
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Data Sources" />

            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex flex-wrap items-center justify-between gap-4">
                    <Heading
                        title="Data Sources"
                        description="Manage external MySQL database connections and trigger backups"
                    />
                    {isAdmin && (
                        <Button asChild>
                            <Link href={dataSourceCreate().url}>
                                <Plus className="mr-2 h-4 w-4" />
                                Add Data Source
                            </Link>
                        </Button>
                    )}
                </div>

                <div className="flex flex-wrap items-center gap-3">
                    <div className="relative flex-1 min-w-[220px] max-w-sm">
                        <Search className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                        <Input
                            placeholder="Search name, host, database..."
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            onKeyDown={(e) => e.key === 'Enter' && applyFilter({ search })}
                            className="pl-9"
                        />
                    </div>
                    <Select
                        value={filters.backup_status || 'all'}
                        onValueChange={(v) => applyFilter({ backup_status: v === 'all' ? '' : v })}
                    >
                        <SelectTrigger className="w-[180px]">
                            <SelectValue placeholder="Backup health" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="all">All Health</SelectItem>
                            <SelectItem value="healthy">Healthy (&lt;24h)</SelectItem>
                            <SelectItem value="stale">Stale (&gt;24h)</SelectItem>
                            <SelectItem value="failed">Failed</SelectItem>
                            <SelectItem value="none">No backups</SelectItem>
                        </SelectContent>
                    </Select>
                    <Button variant="outline" onClick={() => applyFilter({ search })}>
                        Filter
                    </Button>
                </div>

                <div className="rounded-md border bg-card">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Name</TableHead>
                                <TableHead>Host</TableHead>
                                <TableHead>Database</TableHead>
                                <TableHead>State</TableHead>
                                <TableHead>Last Backup</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {dataSources.data.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={6} className="text-center text-muted-foreground">
                                        No data sources found.
                                    </TableCell>
                                </TableRow>
                            ) : (
                                dataSources.data.map((ds) => (
                                    <TableRow key={ds.id}>
                                        <TableCell className="font-medium">{ds.name}</TableCell>
                                        <TableCell className="font-mono text-xs">
                                            {ds.host}:{ds.port}
                                        </TableCell>
                                        <TableCell className="font-mono text-xs">{ds.database}</TableCell>
                                        <TableCell>
                                            <Badge variant={ds.is_active ? 'default' : 'secondary'}>
                                                {ds.is_active ? 'Active' : 'Disabled'}
                                            </Badge>
                                        </TableCell>
                                        <TableCell>
                                            <BackupStatusBadge status={ds.latest_backup_log?.status} />
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <div className="flex items-center justify-end gap-1">
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    disabled={busyId === `test-${ds.id}`}
                                                    onClick={() => handleTest(ds)}
                                                    title="Test connection"
                                                >
                                                    {busyId === `test-${ds.id}` ? (
                                                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                                    ) : (
                                                        <PlugZap className="h-3.5 w-3.5" />
                                                    )}
                                                </Button>
                                                <Button
                                                    size="sm"
                                                    variant="secondary"
                                                    disabled={busyId === `backup-${ds.id}`}
                                                    onClick={() => handleBackup(ds)}
                                                    title="Backup now"
                                                >
                                                    {busyId === `backup-${ds.id}` ? (
                                                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                                    ) : (
                                                        <Play className="h-3.5 w-3.5" />
                                                    )}
                                                </Button>
                                                {isAdmin && (
                                                    <>
                                                        <Button size="sm" variant="ghost" asChild>
                                                            <Link href={dataSourceEdit(ds.id).url}>
                                                                <Pencil className="h-3.5 w-3.5" />
                                                            </Link>
                                                        </Button>
                                                        <AlertDialog>
                                                            <AlertDialogTrigger asChild>
                                                                <Button size="sm" variant="ghost" className="text-destructive">
                                                                    <Trash2 className="h-3.5 w-3.5" />
                                                                </Button>
                                                            </AlertDialogTrigger>
                                                            <AlertDialogContent>
                                                                <AlertDialogHeader>
                                                                    <AlertDialogTitle>Delete {ds.name}?</AlertDialogTitle>
                                                                    <AlertDialogDescription>
                                                                        This will remove the data source configuration. Existing backup logs are protected by foreign key constraints.
                                                                    </AlertDialogDescription>
                                                                </AlertDialogHeader>
                                                                <AlertDialogFooter>
                                                                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                                                                    <AlertDialogAction
                                                                        onClick={() =>
                                                                            router.delete(dataSourceDestroy(ds.id).url)
                                                                        }
                                                                    >
                                                                        Delete
                                                                    </AlertDialogAction>
                                                                </AlertDialogFooter>
                                                            </AlertDialogContent>
                                                        </AlertDialog>
                                                    </>
                                                )}
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))
                            )}
                        </TableBody>
                    </Table>
                </div>

                {dataSources.last_page > 1 && (
                    <div className="flex items-center justify-between text-sm text-muted-foreground">
                        <span>
                            Page {dataSources.current_page} of {dataSources.last_page} ({dataSources.total} total)
                        </span>
                        <div className="flex gap-2">
                            <Button
                                size="sm"
                                variant="outline"
                                disabled={!dataSources.prev_page_url}
                                onClick={() => dataSources.prev_page_url && router.get(dataSources.prev_page_url)}
                            >
                                Previous
                            </Button>
                            <Button
                                size="sm"
                                variant="outline"
                                disabled={!dataSources.next_page_url}
                                onClick={() => dataSources.next_page_url && router.get(dataSources.next_page_url)}
                            >
                                Next
                            </Button>
                        </div>
                    </div>
                )}
            </div>
        </AppLayout>
    );
}
