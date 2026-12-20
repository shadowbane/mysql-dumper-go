import { ScheduleForm } from '@/components/schedules/ScheduleForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { edit as scheduleEdit, index as schedulesIndex } from '@/routes/schedules';
import { type BreadcrumbItem } from '@/types';
import { type DataSource, type Schedule } from '@/types/backup';
import { Head } from '@inertiajs/react';

export default function SchedulesEdit({
    schedule,
    dataSources,
}: {
    schedule: Schedule;
    dataSources: DataSource[];
}) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Schedules', href: schedulesIndex().url },
        { title: schedule.name, href: scheduleEdit(schedule.id).url },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Edit ${schedule.name}`} />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title={`Edit ${schedule.name}`} description="Update schedule timing and target data sources" />
                <ScheduleForm schedule={schedule} dataSources={dataSources} />
            </div>
        </AppLayout>
    );
}
