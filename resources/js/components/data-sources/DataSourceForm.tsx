import InputError from '@/components/input-error';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import {
    index as dataSourcesIndex,
    store as dataSourceStore,
    testConnection,
    testConnectionData,
    update as dataSourceUpdate,
} from '@/routes/data-sources';
import { dataSourceSchema } from '@/schemas/data-source';
import { type DataSource } from '@/types/backup';
import { Link, router } from '@inertiajs/react';
import axios from 'axios';
import { Loader2, PlugZap } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { toast } from 'sonner';

interface DataSourceFormProps {
    dataSource?: DataSource;
}

export function DataSourceForm({ dataSource }: DataSourceFormProps) {
    const isEdit = Boolean(dataSource);
    const [name, setName] = useState(dataSource?.name ?? '');
    const [host, setHost] = useState(dataSource?.host ?? '');
    const [port, setPort] = useState(String(dataSource?.port ?? 3306));
    const [database, setDatabase] = useState(dataSource?.database ?? '');
    const [username, setUsername] = useState(dataSource?.username ?? '');
    const [password, setPassword] = useState('');
    const [isActive, setIsActive] = useState(dataSource?.is_active ?? true);
    const [skippedTables, setSkippedTables] = useState((dataSource?.skipped_tables ?? []).join(', '));
    const [structureOnly, setStructureOnly] = useState((dataSource?.structure_only ?? []).join(', '));
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [submitting, setSubmitting] = useState(false);
    const [testing, setTesting] = useState(false);

    const parseList = (raw: string) =>
        raw
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);

    const handleTestConnection = async () => {
        setTesting(true);
        try {
            if (isEdit && dataSource && !password) {
                const res = await axios.post(testConnection(dataSource.id).url);
                toast.success(res.data.message || 'Connection successful');
            } else {
                const res = await axios.post(testConnectionData.url(), {
                    host,
                    port: Number(port),
                    database,
                    username,
                    password,
                });
                toast.success(res.data.message || 'Connection successful');
            }
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : 'Connection failed';
            toast.error(msg);
        } finally {
            setTesting(false);
        }
    };

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        const parsed = dataSourceSchema.safeParse({
            name,
            host,
            port,
            database,
            username,
            password,
            is_active: isActive,
            skipped_tables: skippedTables,
            structure_only: structureOnly,
        });
        if (!parsed.success) {
            const fieldErrors: Record<string, string> = {};
            for (const issue of parsed.error.issues) {
                const key = String(issue.path[0] ?? 'form');
                fieldErrors[key] = issue.message;
            }
            setErrors(fieldErrors);
            return;
        }
        if (!isEdit && !password) {
            setErrors({ password: 'Password is required.' });
            return;
        }

        setErrors({});
        setSubmitting(true);
        const payload = {
            name: parsed.data.name,
            host: parsed.data.host,
            port: parsed.data.port,
            database: parsed.data.database,
            username: parsed.data.username,
            password: password || '',
            is_active: parsed.data.is_active,
            skipped_tables: parseList(skippedTables),
            structure_only: parseList(structureOnly),
        };

        const target = isEdit && dataSource ? dataSourceUpdate(dataSource.id).url : dataSourceStore.url();
        const method = isEdit ? 'put' : 'post';

        router[method](target, payload, {
            onError: (serverErrors) => setErrors(serverErrors as Record<string, string>),
            onFinish: () => setSubmitting(false),
        });
    };

    return (
        <form onSubmit={handleSubmit} className="space-y-6">
            <Card>
                <CardHeader>
                    <CardTitle>Connection Details</CardTitle>
                    <CardDescription>
                        Credentials are stored encrypted with your shared Laravel APP_KEY.
                    </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-4 md:grid-cols-2">
                    <div className="space-y-2 md:col-span-2">
                        <Label htmlFor="name">Friendly Name</Label>
                        <Input
                            id="name"
                            value={name}
                            onChange={(e) => setName(e.target.value)}
                            placeholder="Production Web DB"
                        />
                        <InputError message={errors.name} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="host">Host</Label>
                        <Input
                            id="host"
                            value={host}
                            onChange={(e) => setHost(e.target.value)}
                            placeholder="127.0.0.1"
                        />
                        <InputError message={errors.host} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="port">Port</Label>
                        <Input
                            id="port"
                            type="number"
                            value={port}
                            onChange={(e) => setPort(e.target.value)}
                            placeholder="3306"
                        />
                        <InputError message={errors.port} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="database">Database Name</Label>
                        <Input
                            id="database"
                            value={database}
                            onChange={(e) => setDatabase(e.target.value)}
                            placeholder="my_app"
                        />
                        <InputError message={errors.database} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="username">Username</Label>
                        <Input
                            id="username"
                            value={username}
                            onChange={(e) => setUsername(e.target.value)}
                            placeholder="backup_user"
                        />
                        <InputError message={errors.username} />
                    </div>

                    <div className="space-y-2 md:col-span-2">
                        <Label htmlFor="password">
                            Password {isEdit && <span className="text-muted-foreground">(leave blank to keep current)</span>}
                        </Label>
                        <Input
                            id="password"
                            type="password"
                            value={password}
                            onChange={(e) => setPassword(e.target.value)}
                            autoComplete="new-password"
                        />
                        <InputError message={errors.password} />
                    </div>

                    <div className="flex items-center justify-between rounded-lg border p-3 md:col-span-2">
                        <div>
                            <Label htmlFor="is_active">Active</Label>
                            <p className="text-xs text-muted-foreground">
                                Allow scheduled and manual backups for this data source.
                            </p>
                        </div>
                        <Switch id="is_active" checked={isActive} onCheckedChange={setIsActive} />
                    </div>
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Table Options</CardTitle>
                    <CardDescription>Comma-separated table names for fine-grained dumps.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    <div className="space-y-2">
                        <Label htmlFor="skipped_tables">Skipped Tables</Label>
                        <Textarea
                            id="skipped_tables"
                            value={skippedTables}
                            onChange={(e) => setSkippedTables(e.target.value)}
                            placeholder="telescope_entries, cache, sessions"
                            rows={2}
                        />
                        <InputError message={errors.skipped_tables} />
                    </div>

                    <div className="space-y-2">
                        <Label htmlFor="structure_only">Structure Only Tables</Label>
                        <Textarea
                            id="structure_only"
                            value={structureOnly}
                            onChange={(e) => setStructureOnly(e.target.value)}
                            placeholder="audit_logs, activity_log"
                            rows={2}
                        />
                        <InputError message={errors.structure_only} />
                    </div>
                </CardContent>
            </Card>

            <div className="flex flex-wrap items-center justify-between gap-3">
                <Button type="button" variant="outline" onClick={handleTestConnection} disabled={testing}>
                    {testing ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : <PlugZap className="mr-2 h-4 w-4" />}
                    Test Connection
                </Button>

                <div className="flex items-center gap-2">
                    <Button type="button" variant="ghost" asChild>
                        <Link href={dataSourcesIndex().url}>Cancel</Link>
                    </Button>
                    <Button type="submit" disabled={submitting}>
                        {submitting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                        {isEdit ? 'Update Data Source' : 'Create Data Source'}
                    </Button>
                </div>
            </div>
        </form>
    );
}
