import { BackupStatusBadge } from '@/components/backup-status-badge';
import Heading from '@/components/heading';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/app-layout';
import { show as backupLogShow } from '@/routes/backup-logs';
import { edit as scheduleEdit, index as schedulesIndex, show as scheduleShow } from '@/routes/schedules';
import { type BreadcrumbItem } from '@/types';
import { type Schedule } from '@/types/backup';
import { Head, Link } from '@inertiajs/react';
import { Pencil } from 'lucide-react';

export default function SchedulesShow({ schedule }: { schedule: Schedule }) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Schedules', href: schedulesIndex().url },
        { title: schedule.name, href: scheduleShow(schedule.id).url },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={schedule.name} />
            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex flex-wrap items-center justify-between gap-4">
                    <Heading
                        title={schedule.name}
                        description={schedule.description ?? `${schedule.human_time} · ${schedule.human_days}`}
                    />
                    <Button variant="outline" asChild>
                        <Link href={scheduleEdit(schedule.id).url}>
                            <Pencil className="mr-2 h-4 w-4" />
                            Edit
                        </Link>
                    </Button>
                </div>

                <div className="grid gap-4 md:grid-cols-3">
                    <Card>
                        <CardHeader className="pb-2">
                            <CardDescription>Schedule Time</CardDescription>
                            <CardTitle className="font-mono text-lg">{schedule.human_time}</CardTitle>
                        </CardHeader>
                        <CardContent className="text-sm text-muted-foreground">{schedule.human_days}</CardContent>
                    </Card>
                    <Card>
                        <CardHeader className="pb-2">
                            <CardDescription>Status</CardDescription>
                            <CardTitle>
                                <Badge variant={schedule.is_active ? 'default' : 'secondary'}>
                                    {schedule.is_active ? 'Active' : 'Paused'}
                                </Badge>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="text-xs text-muted-foreground">
                            Next: {schedule.next_run_at ? new Date(schedule.next_run_at).toLocaleString() : '—'}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader className="pb-2">
                            <CardDescription>Data Sources</CardDescription>
                            <CardTitle className="text-lg">{schedule.data_sources?.length ?? 0}</CardTitle>
                        </CardHeader>
                        <CardContent className="text-xs text-muted-foreground">
                            {(schedule.data_sources ?? []).map((d) => d.name).join(', ') || 'None'}
                        </CardContent>
                    </Card>
                </div>

                <Card>
                    <CardHeader>
                        <CardTitle>Recent Runs</CardTitle>
                        <CardDescription>Latest 10 backup logs triggered by this schedule</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Data Source</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Size</TableHead>
                                    <TableHead>Duration</TableHead>
                                    <TableHead className="text-right">Created</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {(schedule.backup_logs ?? []).length === 0 ? (
                                    <TableRow>
                                        <TableCell colSpan={5} className="text-center text-muted-foreground">
                                            No runs recorded yet.
                                        </TableCell>
                                    </TableRow>
                                ) : (
                                    (schedule.backup_logs ?? []).map((l) => (
                                        <TableRow key={l.id}>
                                            <TableCell>
                                                <Link href={backupLogShow(l.id).url} className="font-medium hover:underline">
                                                    {l.data_source?.name ?? l.data_source_id}
                                                </Link>
                                            </TableCell>
                                            <TableCell>
                                                <BackupStatusBadge status={l.status} />
                                            </TableCell>
                                            <TableCell>{l.human_size ?? '0 B'}</TableCell>
                                            <TableCell>{l.human_duration ?? '—'}</TableCell>
                                            <TableCell className="text-right text-xs text-muted-foreground">
                                                {new Date(l.created_at).toLocaleString()}
                                            </TableCell>
                                        </TableRow>
                                    ))
                                )}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}
