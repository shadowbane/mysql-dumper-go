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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import AppLayout from '@/layouts/app-layout';
import {
    create as scheduleCreate,
    destroy as scheduleDestroy,
    edit as scheduleEdit,
    index as schedulesIndex,
    show as scheduleShow,
} from '@/routes/schedules';
import { type BreadcrumbItem } from '@/types';
import { type Schedule } from '@/types/backup';
import { type PaginatedResponse } from '@/types/paginated-response';
import { Head, Link, router } from '@inertiajs/react';
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Schedules', href: schedulesIndex().url },
];

export default function SchedulesIndex({ schedules }: { schedules: PaginatedResponse<Schedule> }) {
    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Schedules" />

            <div className="flex flex-1 flex-col gap-6 p-4 md:p-6">
                <div className="flex flex-wrap items-center justify-between gap-4">
                    <Heading title="Schedules" description="Configure automated UTC backup schedules" />
                    <Button asChild>
                        <Link href={scheduleCreate().url}>
                            <Plus className="mr-2 h-4 w-4" />
                            New Schedule
                        </Link>
                    </Button>
                </div>

                <div className="rounded-md border bg-card">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Name</TableHead>
                                <TableHead>Time</TableHead>
                                <TableHead>Days</TableHead>
                                <TableHead>Sources</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Last Run</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {schedules.data.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={7} className="text-center text-muted-foreground">
                                        No schedules created yet.
                                    </TableCell>
                                </TableRow>
                            ) : (
                                schedules.data.map((s) => (
                                    <TableRow key={s.id}>
                                        <TableCell className="font-medium">
                                            <Link href={scheduleShow(s.id).url} className="hover:underline">
                                                {s.name}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="font-mono text-xs">{s.human_time}</TableCell>
                                        <TableCell className="text-sm">{s.human_days}</TableCell>
                                        <TableCell>{s.data_sources?.length ?? 0}</TableCell>
                                        <TableCell>
                                            <Badge variant={s.is_active ? 'default' : 'secondary'}>
                                                {s.is_active ? 'Active' : 'Paused'}
                                            </Badge>
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground">
                                            {s.last_run_at ? new Date(s.last_run_at).toLocaleString() : 'Never'}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <div className="flex items-center justify-end gap-1">
                                                <Button size="sm" variant="ghost" asChild>
                                                    <Link href={scheduleShow(s.id).url}>
                                                        <Eye className="h-3.5 w-3.5" />
                                                    </Link>
                                                </Button>
                                                <Button size="sm" variant="ghost" asChild>
                                                    <Link href={scheduleEdit(s.id).url}>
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
                                                            <AlertDialogTitle>Delete {s.name}?</AlertDialogTitle>
                                                            <AlertDialogDescription>
                                                                Existing backup logs will remain intact with their schedule link cleared.
                                                            </AlertDialogDescription>
                                                        </AlertDialogHeader>
                                                        <AlertDialogFooter>
                                                            <AlertDialogCancel>Cancel</AlertDialogCancel>
                                                            <AlertDialogAction
                                                                onClick={() => router.delete(scheduleDestroy(s.id).url)}
                                                            >
                                                                Delete
                                                            </AlertDialogAction>
                                                        </AlertDialogFooter>
                                                    </AlertDialogContent>
                                                </AlertDialog>
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                ))
                            )}
                        </TableBody>
                    </Table>
                </div>
            </div>
        </AppLayout>
    );
}
