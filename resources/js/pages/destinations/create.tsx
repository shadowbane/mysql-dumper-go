import { DestinationForm } from '@/components/destinations/DestinationForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { create as destinationCreate, index as destinationsIndex } from '@/routes/destinations';
import { type BreadcrumbItem } from '@/types';
import { Head } from '@inertiajs/react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Destinations', href: destinationsIndex.url() },
    { title: 'Create', href: destinationCreate.url() },
];

export default function DestinationsCreate() {
    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Add Backup Destination" />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading
                    title="Add Backup Destination"
                    description="Register a Local, S3-compatible, or SSH-key SFTP storage target."
                />
                <DestinationForm />
            </div>
        </AppLayout>
    );
}
