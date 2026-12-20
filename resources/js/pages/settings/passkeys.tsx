import HeadingSmall from '@/components/heading-small';
import InputError from '@/components/input-error';
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Spinner } from '@/components/ui/spinner';
import AppLayout from '@/layouts/app-layout';
import SettingsLayout from '@/layouts/settings/layout';
import { createPasskey, passkeyErrorMessage, passkeysSupported } from '@/lib/passkeys';
import {
    destroy as passkeyDestroy,
    index as passkeysIndex,
    options as passkeyOptions,
    store as passkeyStore,
    update as passkeyUpdate,
} from '@/routes/passkeys';
import { type BreadcrumbItem } from '@/types';
import { type Passkey } from '@/types/passkey';
import { Head, router } from '@inertiajs/react';
import { Fingerprint, Pencil, Plus, ShieldCheck, Trash2 } from 'lucide-react';
import { type FormEvent, useEffect, useState } from 'react';

const breadcrumbs: BreadcrumbItem[] = [
    { title: 'Passkeys', href: passkeysIndex.url() },
];

interface PasskeysPageProps {
    passkeys: Passkey[];
}

function defaultPasskeyName(): string {
    if (typeof navigator === 'undefined') return 'Passkey';
    const ua = navigator.userAgent;
    if (/iPhone|iPad/.test(ua)) return 'iPhone or iPad';
    if (/Mac OS X/.test(ua)) return 'Mac';
    if (/Android/.test(ua)) return 'Android';
    if (/Windows/.test(ua)) return 'Windows';
    return 'Passkey';
}

function formatDate(iso: string): string {
    return new Date(iso).toLocaleDateString(undefined, {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
    });
}

export default function PasskeysPage({ passkeys }: PasskeysPageProps) {
    const [supported, setSupported] = useState(true);
    const [addOpen, setAddOpen] = useState(false);
    const [addName, setAddName] = useState('');
    const [addBusy, setAddBusy] = useState(false);
    const [addError, setAddError] = useState<string | null>(null);

    const [renaming, setRenaming] = useState<Passkey | null>(null);
    const [renameValue, setRenameValue] = useState('');
    const [renameBusy, setRenameBusy] = useState(false);

    const [removing, setRemoving] = useState<Passkey | null>(null);

    useEffect(() => {
        setSupported(passkeysSupported());
    }, []);

    const openAdd = () => {
        setAddName(defaultPasskeyName());
        setAddError(null);
        setAddOpen(true);
    };

    const handleAddSubmit = async (e: FormEvent) => {
        e.preventDefault();
        if (!addName.trim()) {
            setAddError('Please enter a name for this passkey.');
            return;
        }
        setAddError(null);
        setAddBusy(true);

        try {
            const credential = await createPasskey(passkeyOptions.url());
            router.post(
                passkeyStore.url(),
                { name: addName.trim(), credential },
                {
                    preserveScroll: true,
                    onSuccess: () => {
                        setAddOpen(false);
                    },
                    onError: (errs) => {
                        setAddError(errs.credential || errs.name || 'Failed to save passkey.');
                    },
                    onFinish: () => setAddBusy(false),
                },
            );
        } catch (err) {
            setAddBusy(false);
            const msg = passkeyErrorMessage(err);
            if (msg) setAddError(msg);
        }
    };

    const handleRenameSubmit = (e: FormEvent) => {
        e.preventDefault();
        if (!renaming || !renameValue.trim()) return;
        setRenameBusy(true);
        router.patch(
            passkeyUpdate.url(renaming.id),
            { name: renameValue.trim() },
            {
                preserveScroll: true,
                onSuccess: () => setRenaming(null),
                onFinish: () => setRenameBusy(false),
            },
        );
    };

    const handleDelete = () => {
        if (!removing) return;
        router.delete(passkeyDestroy.url(removing.id), {
            preserveScroll: true,
            onFinish: () => setRemoving(null),
        });
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title="Passkeys" />

            <SettingsLayout>
                <div className="space-y-6">
                    <div className="flex flex-wrap items-start justify-between gap-4">
                        <HeadingSmall
                            title="Passkeys"
                            description="Sign in instantly with Touch ID, Face ID, Windows Hello, or a hardware security key — bypassing emailed login codes."
                        />
                        {supported && (
                            <Button onClick={openAdd} size="sm">
                                <Plus className="mr-1.5 h-4 w-4" />
                                Add Passkey
                            </Button>
                        )}
                    </div>

                    {!supported && (
                        <div className="rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800 dark:border-amber-900/50 dark:bg-amber-950/30 dark:text-amber-300">
                            Your current browser or connection does not support WebAuthn passkeys. Ensure you are
                            visiting over HTTPS.
                        </div>
                    )}

                    {passkeys.length === 0 ? (
                        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed p-8 text-center">
                            <Fingerprint className="mb-3 h-8 w-8 text-muted-foreground" />
                            <p className="text-sm font-medium">No passkeys registered yet</p>
                            <p className="mt-1 max-w-sm text-xs text-muted-foreground">
                                Add a passkey on this device to sign in with biometrics or a security key without
                                waiting for an email code.
                            </p>
                        </div>
                    ) : (
                        <div className="divide-y rounded-lg border">
                            {passkeys.map((pk) => (
                                <div key={pk.id} className="flex items-center justify-between gap-4 p-4">
                                    <div className="flex items-start gap-3">
                                        <div className="mt-0.5 rounded-md bg-muted p-2">
                                            <Fingerprint className="h-4 w-4 text-foreground" />
                                        </div>
                                        <div>
                                            <div className="flex items-center gap-2">
                                                <span className="text-sm font-medium">{pk.name}</span>
                                                {pk.synced && (
                                                    <Badge variant="secondary" className="gap-1 text-[11px]">
                                                        <ShieldCheck className="h-3 w-3 text-emerald-600 dark:text-emerald-400" />
                                                        Synced
                                                    </Badge>
                                                )}
                                            </div>
                                            <p className="mt-0.5 text-xs text-muted-foreground">
                                                Added {formatDate(pk.created_at)}
                                                {pk.last_used_at
                                                    ? ` · Last used ${formatDate(pk.last_used_at)}`
                                                    : ' · Never used'}
                                            </p>
                                        </div>
                                    </div>

                                    <div className="flex items-center gap-1">
                                        <Button
                                            variant="ghost"
                                            size="icon"
                                            title="Rename passkey"
                                            onClick={() => {
                                                setRenaming(pk);
                                                setRenameValue(pk.name);
                                            }}
                                        >
                                            <Pencil className="h-4 w-4" />
                                        </Button>
                                        <Button
                                            variant="ghost"
                                            size="icon"
                                            title="Remove passkey"
                                            className="text-destructive hover:text-destructive"
                                            onClick={() => setRemoving(pk)}
                                        >
                                            <Trash2 className="h-4 w-4" />
                                        </Button>
                                    </div>
                                </div>
                            ))}
                        </div>
                    )}
                </div>

                {/* Add Passkey Dialog */}
                <Dialog open={addOpen} onOpenChange={(open) => !addBusy && setAddOpen(open)}>
                    <DialogContent>
                        <form onSubmit={handleAddSubmit}>
                            <DialogHeader>
                                <DialogTitle>Add a passkey</DialogTitle>
                                <DialogDescription>
                                    Give this passkey a recognizable name, then confirm on your device or security key.
                                </DialogDescription>
                            </DialogHeader>
                            <div className="my-4 space-y-2">
                                <Label htmlFor="passkey-name">Device / Key Name</Label>
                                <Input
                                    id="passkey-name"
                                    value={addName}
                                    onChange={(e) => setAddName(e.target.value)}
                                    placeholder="e.g. MacBook Touch ID"
                                    maxLength={120}
                                    required
                                    autoFocus
                                />
                                <InputError message={addError ?? undefined} />
                            </div>
                            <DialogFooter>
                                <Button
                                    type="button"
                                    variant="outline"
                                    onClick={() => setAddOpen(false)}
                                    disabled={addBusy}
                                >
                                    Cancel
                                </Button>
                                <Button type="submit" disabled={addBusy}>
                                    {addBusy ? <Spinner /> : <Fingerprint className="mr-1.5 h-4 w-4" />}
                                    Continue
                                </Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>

                {/* Rename Passkey Dialog */}
                <Dialog open={Boolean(renaming)} onOpenChange={(open) => !open && setRenaming(null)}>
                    <DialogContent>
                        <form onSubmit={handleRenameSubmit}>
                            <DialogHeader>
                                <DialogTitle>Rename passkey</DialogTitle>
                            </DialogHeader>
                            <div className="my-4 space-y-2">
                                <Label htmlFor="rename-passkey">Name</Label>
                                <Input
                                    id="rename-passkey"
                                    value={renameValue}
                                    onChange={(e) => setRenameValue(e.target.value)}
                                    maxLength={120}
                                    required
                                    autoFocus
                                />
                            </div>
                            <DialogFooter>
                                <Button type="button" variant="outline" onClick={() => setRenaming(null)}>
                                    Cancel
                                </Button>
                                <Button type="submit" disabled={renameBusy}>
                                    {renameBusy && <Spinner />}
                                    Save
                                </Button>
                            </DialogFooter>
                        </form>
                    </DialogContent>
                </Dialog>

                {/* Remove Passkey Confirmation */}
                <AlertDialog open={Boolean(removing)} onOpenChange={(open) => !open && setRemoving(null)}>
                    <AlertDialogContent>
                        <AlertDialogHeader>
                            <AlertDialogTitle>Remove passkey?</AlertDialogTitle>
                            <AlertDialogDescription>
                                Remove <strong>{removing?.name}</strong>? You can still sign in using an emailed
                                8-character sign-in code or another passkey.
                            </AlertDialogDescription>
                        </AlertDialogHeader>
                        <AlertDialogFooter>
                            <AlertDialogCancel>Cancel</AlertDialogCancel>
                            <AlertDialogAction
                                onClick={handleDelete}
                                className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
                            >
                                Remove
                            </AlertDialogAction>
                        </AlertDialogFooter>
                    </AlertDialogContent>
                </AlertDialog>
            </SettingsLayout>
        </AppLayout>
    );
}
