import { ScheduleForm } from '@/components/schedules/ScheduleForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { create as scheduleCreate, index as schedulesIndex } from '@/routes/schedules';
import { type BreadcrumbItem } from '@/types';
import { type DataSource } from '@/types/backup';
import { Head } from '@inertiajs/react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Schedules', href: schedulesIndex().url },
    { title: 'Create', href: scheduleCreate().url },
];

export default function SchedulesCreate({ dataSources }: { dataSources: DataSource[] }) {
    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Create Schedule" />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title="Create Schedule" description="Automate backups for one or more MySQL databases" />
                <ScheduleForm dataSources={dataSources} />
            </div>
        </AppLayout>
    );
}
