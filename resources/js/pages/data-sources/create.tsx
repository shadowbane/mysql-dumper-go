import { DataSourceForm } from '@/components/data-sources/DataSourceForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { create as dataSourceCreate, index as dataSourcesIndex } from '@/routes/data-sources';
import { type BreadcrumbItem } from '@/types';
import { Head } from '@inertiajs/react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Data Sources', href: dataSourcesIndex().url },
    { title: 'Create', href: dataSourceCreate().url },
];

export default function DataSourcesCreate() {
    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Add Data Source" />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title="Add Data Source" description="Register a new MySQL database for automated backups" />
                <DataSourceForm />
            </div>
        </AppLayout>
    );
}
