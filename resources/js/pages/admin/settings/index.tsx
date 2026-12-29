import { SystemUpdateCard } from '@/components/settings/SystemUpdateCard';
import { Badge } from '@/components/ui/badge';
import { DataTable } from '@/components/ui/data-table-server-side';
import { createDynamicColumns } from '@/components/ui/data-table/columns/column-factory';
import { type ColumnConfig } from '@/components/ui/data-table/columns/types';
import AppLayout from '@/layouts/app-layout';
import { edit as settingEdit, index as settingsIndex } from '@/routes/settings';
import { type BreadcrumbItem } from '@/types';
import { type Permissions } from '@/types/page-permission';
import { type PaginatedResponse } from '@/types/paginated-response';
import { type SettingWithField } from '@/types/setting';
import { Head, router } from '@inertiajs/react';
import { Lock, Settings as SettingsIcon } from 'lucide-react';
import { useMemo } from 'react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Administration', href: settingsIndex.url() },
    { title: 'Settings', href: settingsIndex.url() },
];

interface SettingsIndexProps {
    settings: PaginatedResponse<SettingWithField>;
    groups: string[];
    permissions: Permissions;
}

function renderSettingValue(setting: SettingWithField) {
    const def = setting.field_definition;
    const raw = setting.value ?? '';

    if (def.type === 'secret') {
        return setting.has_secret ? (
            <Badge variant="secondary" className="gap-1 font-mono text-xs">
                <Lock className="h-3 w-3" />
                Encrypted
            </Badge>
        ) : (
            <span className="text-xs text-muted-foreground">Not set</span>
        );
    }

    if (def.type === 'checkbox') {
        const enabled = raw === '1' || raw === 'true';
        return enabled ? (
            <Badge
                variant="outline"
                className="border-green-200 bg-green-100 text-green-800 dark:border-green-800 dark:bg-green-950/20 dark:text-green-300"
            >
                Enabled
            </Badge>
        ) : (
            <Badge variant="outline" className="text-muted-foreground">
                Disabled
            </Badge>
        );
    }

    if (def.type === 'select2_from_array' && def.options && raw in def.options) {
        return <Badge variant="secondary">{def.options[raw]}</Badge>;
    }

    if (!raw) {
        return <span className="text-xs text-muted-foreground">—</span>;
    }

    return <span className="font-mono text-sm">{raw}</span>;
}

export default function SettingsIndex({ settings, groups = [], permissions }: SettingsIndexProps) {
    const columns = useMemo(() => {
        const configs: ColumnConfig[] = [
            {
                type: 'custom',
                name: 'name',
                label: 'Setting',
                sortable: true,
                transform: (_value, row: SettingWithField) => (
                    <div>
                        <div className="font-medium">{row.name}</div>
                        {row.description && (
                            <div className="mt-0.5 text-xs text-muted-foreground">
                                {row.description}
                            </div>
                        )}
                    </div>
                ),
            },
            {
                type: 'custom',
                name: 'key',
                label: 'Key',
                sortable: true,
                hideOnMobile: true,
                transform: (_value, row: SettingWithField) => (
                    <code className="rounded bg-muted px-1.5 py-0.5 text-xs">{row.key}</code>
                ),
            },
            {
                type: 'custom',
                name: 'value',
                label: 'Value',
                sortable: false,
                transform: (_value, row: SettingWithField) => renderSettingValue(row),
            },
        ];
        return createDynamicColumns<SettingWithField>(configs);
    }, []);

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="System Settings" />

            <div className="flex flex-1 flex-col gap-4 rounded-xl p-4">
                <SystemUpdateCard />
                <DataTable<SettingWithField, unknown>
                    pageTitle="System Settings"
                    pageSubtitle="Manage dynamic runtime configuration across the web server, backup workers, and scheduler without restarts."
                    columns={columns}
                    data={settings}
                    onlyProps={['settings']}
                    enableSearch={true}
                    searchPlaceholder="Search key, name, description..."
                    filters={
                        groups.length > 0
                            ? [
                                  {
                                      type: 'select',
                                      identifier: 'group',
                                      label: 'Group',
                                      options: groups.map((g) => ({
                                          label: g.charAt(0).toUpperCase() + g.slice(1),
                                          value: g,
                                      })),
                                  },
                              ]
                            : []
                    }
                    emptyState={{
                        icon: SettingsIcon,
                        title: 'No settings found',
                        description: 'Run the database seeder to populate default dynamic settings.',
                    }}
                    rowClick={{
                        enabled: Boolean(permissions?.update),
                        action: 'function',
                        onClick: (row) => router.visit(settingEdit.url(row.id)),
                        stopPropagation: true,
                        excludeClickOnColumns: ['actions'],
                    }}
                    actions={{
                        edit: {
                            enabled: Boolean(permissions?.update),
                            baseUrl: settingsIndex.url(),
                        },
                    }}
                />
            </div>
        </AppLayout>
    );
}
