import { DataSourceForm } from '@/components/data-sources/DataSourceForm';
import Heading from '@/components/heading';
import AppLayout from '@/layouts/app-layout';
import { edit as dataSourceEdit, index as dataSourcesIndex } from '@/routes/data-sources';
import { type BreadcrumbItem } from '@/types';
import { type DataSource } from '@/types/backup';
import { Head } from '@inertiajs/react';

export default function DataSourcesEdit({ dataSource }: { dataSource: DataSource }) {
    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Data Sources', href: dataSourcesIndex().url },
        { title: dataSource.name, href: dataSourceEdit(dataSource.id).url },
    ];

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Edit ${dataSource.name}`} />
            <div className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 p-4 md:p-6">
                <Heading title={`Edit ${dataSource.name}`} description="Update MySQL connection settings and table filters" />
                <DataSourceForm dataSource={dataSource} />
            </div>
        </AppLayout>
    );
}
