import { DestinationForm } from '@/components/destinations/DestinationForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { edit as destinationEdit, index as destinationsIndex } from '@/routes/destinations';
import { type BreadcrumbItem } from '@/types';
import { type BackupDestination } from '@/types/destination';
import { Head } from '@inertiajs/react';

interface DestinationsEditProps {
    destination: BackupDestination;
}

export default function DestinationsEdit({ destination }: DestinationsEditProps) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Destinations', href: destinationsIndex.url() },
        { title: destination.name, href: destinationEdit.url(destination.id) },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Edit ${destination.name}`} />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading
                    title={`Edit ${destination.name}`}
                    description="Update destination configuration or rotate encrypted credentials."
                />
                <DestinationForm destination={destination} />
            </div>
        </AppLayout>
    );
}
