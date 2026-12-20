import InputError from '@/components/input-error';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { index as userIndex, store as userStore, update as userUpdate } from '@/routes/user';
import { type User } from '@/types';
import { type DataSource } from '@/types/backup';
import { Link, router } from '@inertiajs/react';
import { Loader2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';

interface RoleItem {
    id: number;
    name: string;
    slug: string;
    description?: string | null;
}

interface BackupUserFormProps {
    user?: User;
    roles: RoleItem[];
    dataSources: DataSource[];
    initialRoleIds?: number[];
    initialDataSourceIds?: string[];
}

export function BackupUserForm({
    user,
    roles,
    dataSources,
    initialRoleIds = [],
    initialDataSourceIds = [],
}: BackupUserFormProps) {
    const isEdit = Boolean(user);
    const [name, setName] = useState(user?.name ?? '');
    const [email, setEmail] = useState(user?.email ?? '');
    const [password, setPassword] = useState('');
    const [selectedRoles, setSelectedRoles] = useState<number[]>(initialRoleIds);
    const [selectedSources, setSelectedSources] = useState<string[]>(initialDataSourceIds);
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [submitting, setSubmitting] = useState(false);

    const toggleRole = (id: number) => {
        setSelectedRoles((prev) => (prev.includes(id) ? prev.filter((r) => r !== id) : [...prev, id]));
    };

    const toggleSource = (id: string) => {
        setSelectedSources((prev) => (prev.includes(id) ? prev.filter((s) => s !== id) : [...prev, id]));
    };

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        setErrors({});
        setSubmitting(true);
        const payload = {
            name,
            email,
            password,
            roles: selectedRoles,
            data_sources: selectedSources,
        };
        const target = isEdit && user ? userUpdate(user.id).url : userStore.url();
        router[isEdit ? 'put' : 'post'](target, payload, {
            onError: (serverErrors) => setErrors(serverErrors as Record<string, string>),
            onFinish: () => setSubmitting(false),
        });
    };

    return (
        <form onSubmit={handleSubmit} className="space-y-6">
            <Card>
                <CardHeader>
                    <CardTitle>Account Information</CardTitle>
                    <CardDescription>User profile and sign-in credentials.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    <div className="space-y-2">
                        <Label htmlFor="name">Name</Label>
                        <Input id="name" value={name} onChange={(e) => setName(e.target.value)} required />
                        <InputError message={errors.name} />
                    </div>
                    <div className="space-y-2">
                        <Label htmlFor="email">Email</Label>
                        <Input
                            id="email"
                            type="email"
                            value={email}
                            onChange={(e) => setEmail(e.target.value)}
                            required
                        />
                        <InputError message={errors.email} />
                    </div>
                    <div className="space-y-2">
                        <Label htmlFor="password">
                            Password {isEdit && <span className="text-muted-foreground">(leave blank to keep current)</span>}
                        </Label>
                        <Input
                            id="password"
                            type="password"
                            value={password}
                            onChange={(e) => setPassword(e.target.value)}
                            required={!isEdit}
                            autoComplete="new-password"
                        />
                        <InputError message={errors.password} />
                    </div>
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Roles</CardTitle>
                    <CardDescription>Administrators can access all data sources and admin menus.</CardDescription>
                </CardHeader>
                <CardContent className="space-y-2">
                    <div className="grid gap-2 sm:grid-cols-2">
                        {roles.map((r) => (
                            <label key={r.id} className="flex cursor-pointer items-center gap-2 rounded-md border p-3 text-sm">
                                <Checkbox
                                    checked={selectedRoles.includes(r.id)}
                                    onCheckedChange={() => toggleRole(r.id)}
                                />
                                <div>
                                    <div className="font-medium">{r.name}</div>
                                    {r.description && (
                                        <div className="text-xs text-muted-foreground">{r.description}</div>
                                    )}
                                </div>
                            </label>
                        ))}
                    </div>
                    <InputError message={errors.roles} />
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Assigned Data Sources</CardTitle>
                    <CardDescription>
                        For non-administrator members, grant access to specific databases.
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    {dataSources.length === 0 ? (
                        <p className="text-sm text-muted-foreground">No data sources available.</p>
                    ) : (
                        <div className="grid gap-2 sm:grid-cols-2">
                            {dataSources.map((ds) => (
                                <label key={ds.id} className="flex cursor-pointer items-center gap-2 rounded-md border p-3 text-sm">
                                    <Checkbox
                                        checked={selectedSources.includes(ds.id)}
                                        onCheckedChange={() => toggleSource(ds.id)}
                                    />
                                    <div className="min-w-0">
                                        <div className="truncate font-medium">{ds.name}</div>
                                        <div className="truncate font-mono text-xs text-muted-foreground">
                                            {ds.host}/{ds.database}
                                        </div>
                                    </div>
                                </label>
                            ))}
                        </div>
                    )}
                </CardContent>
            </Card>

            <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" asChild>
                    <Link href={userIndex().url}>Cancel</Link>
                </Button>
                <Button type="submit" disabled={submitting}>
                    {submitting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
                    {isEdit ? 'Update User' : 'Create User'}
                </Button>
            </div>
        </form>
    );
}
