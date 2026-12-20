import InputError from '@/components/input-error';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import {
    index as destinationsIndex,
    store as destinationStore,
    testConnectionData,
    update as destinationUpdate,
} from '@/routes/destinations';
import { type BackupDestination, type DestinationDriver } from '@/types/destination';
import { Link, useForm } from '@inertiajs/react';
import axios from 'axios';
import { KeyRound, Loader2, PlugZap, Save, ShieldCheck } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { toast } from 'sonner';

interface DestinationFormProps {
    destination?: BackupDestination;
}

function slugifyDisk(name: string): string {
    return name
        .toLowerCase()
        .trim()
        .replace(/[^a-z0-9]+/g, '_')
        .replace(/^_+|_+$/g, '')
        .slice(0, 64);
}

export function DestinationForm({ destination }: DestinationFormProps) {
    const isEdit = Boolean(destination);
    const cfg = destination?.config ?? {};
    const [diskTouched, setDiskTouched] = useState(isEdit);
    const [testing, setTesting] = useState(false);

    const { data, setData, post, put, processing, errors } = useForm({
        id: destination?.id ?? '',
        name: destination?.name ?? '',
        driver: (destination?.driver ?? 's3') as DestinationDriver,
        disk: destination?.disk ?? '',
        path: destination?.path ?? 'database-backups',
        is_active: destination?.is_active ?? true,

        // Local & SFTP root
        root: cfg.root ?? (destination?.driver === 'sftp' ? '/backups' : ''),

        // S3
        bucket: cfg.bucket ?? '',
        region: cfg.region ?? 'us-east-1',
        endpoint: cfg.endpoint ?? '',
        url: cfg.url ?? '',
        use_path_style_endpoint: Boolean(cfg.use_path_style_endpoint),
        access_key_id: '',
        secret_access_key: '',
        session_token: '',

        // SFTP (SSH key only)
        host: cfg.host ?? '',
        port: cfg.port ?? 22,
        username: cfg.username ?? '',
        private_key: '',
        passphrase: '',
    });

    const handleNameChange = (name: string) => {
        setData((prev) => ({
            ...prev,
            name,
            disk: !diskTouched ? slugifyDisk(name) : prev.disk,
        }));
    };

    const handleDriverChange = (nextDriver: DestinationDriver) => {
        setData((prev) => ({
            ...prev,
            driver: nextDriver,
            root:
                nextDriver === 'sftp' && !prev.root
                    ? '/backups'
                    : nextDriver === 'local' && prev.root === '/backups'
                      ? ''
                      : prev.root,
        }));
    };

    const handleTestConnection = async () => {
        setTesting(true);
        try {
            const res = await axios.post(testConnectionData.url(), data);
            toast.success(res.data.message || 'Connection successful.');
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? err.response.data.message
                    : 'Connection test failed.';
            toast.error(msg);
        } finally {
            setTesting(false);
        }
    };

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        if (isEdit && destination) {
            put(destinationUpdate.url(destination.id));
        } else {
            post(destinationStore.url());
        }
    };

    return (
        <form onSubmit={handleSubmit} className="space-y-6">
            <Card>
                <CardHeader>
                    <CardTitle>General Information</CardTitle>
                    <CardDescription>
                        Identify this storage destination and choose its driver.
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-2">
                            <Label htmlFor="name">Destination Name</Label>
                            <Input
                                id="name"
                                value={data.name}
                                onChange={(e) => handleNameChange(e.target.value)}
                                placeholder="e.g. Primary S3 (Singapore)"
                                required
                            />
                            <InputError message={errors.name} />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="driver">Storage Driver</Label>
                            <Select
                                value={data.driver}
                                onValueChange={(v) => handleDriverChange(v as DestinationDriver)}
                            >
                                <SelectTrigger id="driver">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="s3">S3-Compatible (AWS S3, MinIO, R2, Spaces)</SelectItem>
                                    <SelectItem value="sftp">SFTP (SSH Private Key Only)</SelectItem>
                                    <SelectItem value="local">Local Filesystem</SelectItem>
                                </SelectContent>
                            </Select>
                            <InputError message={errors.driver} />
                        </div>
                    </div>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-2">
                            <Label htmlFor="disk">Disk Identifier</Label>
                            <Input
                                id="disk"
                                value={data.disk}
                                onChange={(e) => {
                                    setDiskTouched(true);
                                    setData('disk', e.target.value.toLowerCase());
                                }}
                                placeholder="e.g. s3_singapore"
                                className="font-mono"
                                required
                            />
                            <p className="text-xs text-muted-foreground">
                                Unique slug stored on backup file records (lowercase letters, numbers, `_`, `-`).
                            </p>
                            <InputError message={errors.disk} />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="path">Directory / Key Prefix</Label>
                            <Input
                                id="path"
                                value={data.path}
                                onChange={(e) => setData('path', e.target.value)}
                                placeholder="database-backups"
                                className="font-mono"
                            />
                            <p className="text-xs text-muted-foreground">
                                Subdirectory or S3 key prefix where archives are uploaded.
                            </p>
                            <InputError message={errors.path} />
                        </div>
                    </div>

                    <div className="flex items-center justify-between rounded-lg border p-4">
                        <div className="space-y-0.5">
                            <Label htmlFor="is_active" className="text-base">
                                Enable Destination
                            </Label>
                            <p className="text-xs text-muted-foreground">
                                Active destinations receive new backups. Disabled destinations remain available for downloading existing archives.
                            </p>
                        </div>
                        <Switch
                            id="is_active"
                            checked={data.is_active}
                            onCheckedChange={(checked) => setData('is_active', checked)}
                        />
                    </div>
                </CardContent>
            </Card>

            {data.driver === 'local' && (
                <Card>
                    <CardHeader>
                        <CardTitle>Local Storage Configuration</CardTitle>
                        <CardDescription>
                            Store compressed backup archives on a local or mounted directory.
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="space-y-2">
                            <Label htmlFor="local-root">Root Directory</Label>
                            <Input
                                id="local-root"
                                value={data.root}
                                onChange={(e) => setData('root', e.target.value)}
                                placeholder="storage/app/private"
                                className="font-mono"
                            />
                            <p className="text-xs text-muted-foreground">
                                Relative to the application root or an absolute mount path. Leave empty to default to{' '}
                                <code>storage/app/private</code>.
                            </p>
                            <InputError message={errors.root} />
                        </div>
                    </CardContent>
                </Card>
            )}

            {data.driver === 's3' && (
                <Card>
                    <CardHeader>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div>
                                <CardTitle>S3-Compatible Storage</CardTitle>
                                <CardDescription>
                                    Add multiple AWS S3, Cloudflare R2, MinIO, or DigitalOcean Spaces buckets.
                                </CardDescription>
                            </div>
                            <Badge variant="secondary" className="gap-1">
                                <ShieldCheck className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
                                ML-KEM-1024 Encrypted Credentials
                            </Badge>
                        </div>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="grid gap-4 sm:grid-cols-2">
                            <div className="space-y-2">
                                <Label htmlFor="bucket">Bucket Name</Label>
                                <Input
                                    id="bucket"
                                    value={data.bucket}
                                    onChange={(e) => setData('bucket', e.target.value)}
                                    placeholder="my-db-backups"
                                    required
                                />
                                <InputError message={errors.bucket} />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="region">Region</Label>
                                <Input
                                    id="region"
                                    value={data.region}
                                    onChange={(e) => setData('region', e.target.value)}
                                    placeholder="us-east-1"
                                    required
                                />
                                <InputError message={errors.region} />
                            </div>
                        </div>

                        <div className="grid gap-4 sm:grid-cols-2">
                            <div className="space-y-2">
                                <Label htmlFor="endpoint">Custom Endpoint (Optional)</Label>
                                <Input
                                    id="endpoint"
                                    value={data.endpoint}
                                    onChange={(e) => setData('endpoint', e.target.value)}
                                    placeholder="https://s3.example.com"
                                />
                                <InputError message={errors.endpoint} />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="url">Public / Custom URL (Optional)</Label>
                                <Input
                                    id="url"
                                    value={data.url}
                                    onChange={(e) => setData('url', e.target.value)}
                                    placeholder="https://cdn.example.com"
                                />
                                <InputError message={errors.url} />
                            </div>
                        </div>

                        <div className="flex items-center justify-between rounded-lg border p-3">
                            <div className="space-y-0.5">
                                <Label htmlFor="path-style">Use Path-Style Endpoint</Label>
                                <p className="text-xs text-muted-foreground">
                                    Required for MinIO and many self-hosted S3 gateways.
                                </p>
                            </div>
                            <Switch
                                id="path-style"
                                checked={data.use_path_style_endpoint}
                                onCheckedChange={(checked) => setData('use_path_style_endpoint', checked)}
                            />
                        </div>

                        <div className="space-y-4 rounded-lg border bg-muted/30 p-4">
                            <div className="text-sm font-medium">
                                Encrypted Credentials{' '}
                                {isEdit && destination?.has_secrets && (
                                    <span className="font-normal text-muted-foreground">
                                        — leave blank to keep existing encrypted values
                                    </span>
                                )}
                            </div>
                            <div className="grid gap-4 sm:grid-cols-2">
                                <div className="space-y-2">
                                    <Label htmlFor="access_key_id">Access Key ID</Label>
                                    <Input
                                        id="access_key_id"
                                        value={data.access_key_id}
                                        onChange={(e) => setData('access_key_id', e.target.value)}
                                        placeholder={
                                            isEdit && destination?.has_secrets
                                                ? '•••••••• (stored encrypted)'
                                                : 'AKIA...'
                                        }
                                        autoComplete="off"
                                    />
                                    <InputError message={errors.access_key_id} />
                                </div>

                                <div className="space-y-2">
                                    <Label htmlFor="secret_access_key">Secret Access Key</Label>
                                    <Input
                                        id="secret_access_key"
                                        type="password"
                                        value={data.secret_access_key}
                                        onChange={(e) => setData('secret_access_key', e.target.value)}
                                        placeholder={
                                            isEdit && destination?.has_secrets
                                                ? '•••••••• (stored encrypted)'
                                                : 'Enter secret access key'
                                        }
                                        autoComplete="new-password"
                                    />
                                    <InputError message={errors.secret_access_key} />
                                </div>
                            </div>

                            <div className="space-y-2">
                                <Label htmlFor="session_token">Session Token (Optional)</Label>
                                <Input
                                    id="session_token"
                                    type="password"
                                    value={data.session_token}
                                    onChange={(e) => setData('session_token', e.target.value)}
                                    placeholder="Optional temporary STS session token"
                                    autoComplete="new-password"
                                />
                                <InputError message={errors.session_token} />
                            </div>
                        </div>
                    </CardContent>
                </Card>
            )}

            {data.driver === 'sftp' && (
                <Card>
                    <CardHeader>
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div>
                                <CardTitle>SFTP Configuration (SSH Key Only)</CardTitle>
                                <CardDescription>
                                    Upload archives over SSH/SFTP using an encrypted private key stored in the database.
                                </CardDescription>
                            </div>
                            <Badge variant="secondary" className="gap-1">
                                <ShieldCheck className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" />
                                ML-KEM-1024 Encrypted Key
                            </Badge>
                        </div>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <Alert>
                            <KeyRound className="h-4 w-4" />
                            <AlertTitle>SSH Private Key Authentication Only</AlertTitle>
                            <AlertDescription>
                                Password authentication is disabled for database-managed SFTP destinations. Paste a valid OpenSSH or PEM private key below; it is encrypted at rest using ML-KEM-1024 + AES-256-GCM.
                            </AlertDescription>
                        </Alert>

                        <div className="grid gap-4 sm:grid-cols-3">
                            <div className="space-y-2 sm:col-span-2">
                                <Label htmlFor="sftp-host">Host</Label>
                                <Input
                                    id="sftp-host"
                                    value={data.host}
                                    onChange={(e) => setData('host', e.target.value)}
                                    placeholder="backup.example.com"
                                    required
                                />
                                <InputError message={errors.host} />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="sftp-port">Port</Label>
                                <Input
                                    id="sftp-port"
                                    type="number"
                                    min={1}
                                    max={65535}
                                    value={data.port}
                                    onChange={(e) => setData('port', Number(e.target.value) || 22)}
                                    required
                                />
                                <InputError message={errors.port} />
                            </div>
                        </div>

                        <div className="grid gap-4 sm:grid-cols-2">
                            <div className="space-y-2">
                                <Label htmlFor="sftp-username">Username</Label>
                                <Input
                                    id="sftp-username"
                                    value={data.username}
                                    onChange={(e) => setData('username', e.target.value)}
                                    placeholder="backupuser"
                                    required
                                />
                                <InputError message={errors.username} />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="sftp-root">Remote Root Directory</Label>
                                <Input
                                    id="sftp-root"
                                    value={data.root}
                                    onChange={(e) => setData('root', e.target.value)}
                                    placeholder="/backups"
                                    className="font-mono"
                                />
                                <InputError message={errors.root} />
                            </div>
                        </div>

                        <div className="space-y-4 rounded-lg border bg-muted/30 p-4">
                            <div className="text-sm font-medium">
                                SSH Private Key{' '}
                                {isEdit && destination?.has_secrets && (
                                    <span className="font-normal text-muted-foreground">
                                        — leave blank to keep existing encrypted key
                                    </span>
                                )}
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="private_key">Private Key (PEM / OpenSSH format)</Label>
                                <Textarea
                                    id="private_key"
                                    rows={6}
                                    value={data.private_key}
                                    onChange={(e) => setData('private_key', e.target.value)}
                                    placeholder={
                                        isEdit && destination?.has_secrets
                                            ? 'Encrypted SSH private key stored — paste a new key here only if rotating'
                                            : '-----BEGIN OPENSSH PRIVATE KEY-----\n...\n-----END OPENSSH PRIVATE KEY-----'
                                    }
                                    className="font-mono text-xs"
                                />
                                <InputError message={errors.private_key} />
                            </div>

                            <div className="space-y-2">
                                <Label htmlFor="passphrase">Key Passphrase (Optional)</Label>
                                <Input
                                    id="passphrase"
                                    type="password"
                                    value={data.passphrase}
                                    onChange={(e) => setData('passphrase', e.target.value)}
                                    placeholder={
                                        isEdit && destination?.has_secrets
                                            ? 'Leave blank to keep existing passphrase'
                                            : 'Only required if the SSH key is passphrase-protected'
                                    }
                                    autoComplete="new-password"
                                />
                                <InputError message={errors.passphrase} />
                            </div>
                        </div>
                    </CardContent>
                </Card>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3">
                <Button
                    type="button"
                    variant="outline"
                    onClick={handleTestConnection}
                    disabled={testing || processing}
                >
                    {testing ? (
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    ) : (
                        <PlugZap className="mr-2 h-4 w-4" />
                    )}
                    Test Connection
                </Button>

                <div className="flex items-center gap-2">
                    <Button variant="outline" type="button" asChild>
                        <Link href={destinationsIndex.url()}>Cancel</Link>
                    </Button>
                    <Button type="submit" disabled={processing}>
                        {processing ? (
                            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        ) : (
                            <Save className="mr-2 h-4 w-4" />
                        )}
                        {isEdit ? 'Update Destination' : 'Create Destination'}
                    </Button>
                </div>
            </div>
        </form>
    );
}
