import { Alert, AlertDescription } from '@/components/ui/alert';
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
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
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
import AppLayout from '@/layouts/app-layout';
import {
    deleteFile,
    downloadFile,
    index as backupLogsIndex,
    lock as lockBackupLog,
    retry as retryBackupLog,
    show as backupLogShow,
} from '@/routes/backup-logs';
import { type BreadcrumbItem, type SharedData } from '@/types';
import { type BackupFile, type BackupLog } from '@/types/backup';
import { Head, Link, router, useForm, usePage } from '@inertiajs/react';
import { format } from 'date-fns';
import {
    AlertTriangle,
    ArrowLeft,
    CheckCircle,
    Clock,
    Database,
    Download,
    Eye,
    EyeOff,
    HardDrive,
    Lock,
    PackageCheck,
    RefreshCw,
    Trash2,
    Unlock,
    UploadCloud,
    XCircle,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import { toast } from 'sonner';

interface Props {
    backupLog: BackupLog;
    errors?: {
        [key: string]: string | undefined;
    };
}

export default function BackupLogShow({ backupLog, errors }: Props) {
    const authUser = usePage<SharedData>().props.auth?.user;
    const isAdmin = Boolean(authUser?.is_administrator);
    const canLock = Boolean(authUser?.can_lock_backup ?? isAdmin);
    const canUnlock = Boolean(authUser?.can_unlock_backup ?? isAdmin);
    const [showDetails, setShowDetails] = useState(false);
    const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
    const [isDeleting, setIsDeleting] = useState(false);
    const [fileToDelete, setFileToDelete] = useState<BackupFile | null>(null);
    const [lockDialogOpen, setLockDialogOpen] = useState(false);
    const [generalErrors, setGeneralErrors] = useState<string[]>([]);

    const breadcrumbs: BreadcrumbItem[] = [
        { title: 'Backup Logs', href: backupLogsIndex().url },
        { title: backupLog.id, href: backupLogShow(backupLog.id).url },
    ];

    const form = useForm<{
        log_id: string;
        locked: boolean;
    }>({
        log_id: '',
        locked: false,
    });

    const normalizeType = (type: string) => {
        const lower = (type || '').toLowerCase();
        if (lower === 'manual') return 'Manual';
        if (lower === 'automated') return 'Automated';
        return type;
    };

    // Handle external errors (server-side validation)
    useEffect(() => {
        if (errors && Object.keys(errors).length > 0) {
            const formErrors: string[] = [];
            const fieldErrors: { [key: string]: string } = {};

            for (const [key, value] of Object.entries(errors)) {
                if (!isNaN(Number(key))) {
                    if (value) formErrors.push(value);
                } else if (form.data[key as keyof typeof form.data] !== undefined) {
                    if (value) fieldErrors[key] = value;
                } else {
                    if (value) formErrors.push(value);
                }
            }

            Object.entries(fieldErrors).forEach(([key, value]) => {
                form.setError(key as keyof typeof form.data, value);
            });

            setGeneralErrors(formErrors);
        } else {
            setGeneralErrors([]);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [errors]);

    const openLockDialog = (isLocking: boolean) => {
        form.setData({
            log_id: '',
            locked: isLocking,
        });
        form.clearErrors();
        setGeneralErrors([]);
        setLockDialogOpen(true);
    };

    const closeLockDialog = () => {
        setLockDialogOpen(false);
        form.reset();
        form.clearErrors();
        setGeneralErrors([]);
    };

    const handleLockSubmit = () => {
        form.post(lockBackupLog(backupLog.id).url, {
            preserveScroll: true,
            onError: () => {
                // Errors are handled by the useEffect above
            },
            onSuccess: () => {
                closeLockDialog();
                router.reload({ only: ['backupLog'] });
            },
        });
    };

    const shouldShowLockButton = () => {
        if (!backupLog.locked && backupLog.files && backupLog.files.length > 0 && canLock) {
            return { show: true, isLocking: true };
        }
        if (backupLog.locked && canUnlock) {
            return { show: true, isLocking: false };
        }
        return { show: false, isLocking: false };
    };

    const downloadIndividualFile = (file: BackupFile) => {
        try {
            if (!file.can_download) {
                toast.error('Download Disabled', {
                    description: 'Downloads are only available for S3-compatible destinations.',
                });
                return;
            }

            window.open(downloadFile(backupLog.id, file.id), '_blank');
        } catch {
            toast.error('Download error', {
                description: 'An error occurred while downloading the backup file.',
            });
        }
    };

    const openIndividualDeleteDialog = (file: BackupFile) => {
        setFileToDelete(file);
        setDeleteDialogOpen(true);
    };

    const closeDeleteDialog = () => {
        setDeleteDialogOpen(false);
        setIsDeleting(false);
        setFileToDelete(null);
    };

    const confirmDeleteBackupFile = () => {
        if (!fileToDelete) return;

        setIsDeleting(true);
        router.delete(deleteFile(backupLog.id, fileToDelete.id).url, {
            preserveScroll: true,
            onError: (errs: Record<string, string>) => {
                const errorMessage =
                    errs?.message ||
                    errs?.error ||
                    errs?.[0] ||
                    'An error occurred while deleting the backup file.';
                toast.error('Delete error', {
                    description: errorMessage,
                });
                closeDeleteDialog();
            },
            onSuccess: () => {
                closeDeleteDialog();
                router.reload({ only: ['backupLog'] });
            },
        });
    };

    const getStatusVariant = (status: string) => {
        switch (status) {
            case 'Completed':
                return 'default';
            case 'Backup Ready':
            case 'Storing to Destinations':
            case 'Running':
            case 'Partially Failed':
                return 'outline';
            case 'Failed':
                return 'destructive';
            case 'Pending':
            default:
                return 'secondary';
        }
    };

    const getTimelineIcon = (status: string) => {
        switch (status) {
            case 'Completed':
                return <CheckCircle className="h-4 w-4 text-green-600" />;
            case 'Backup Ready':
                return <PackageCheck className="h-4 w-4 text-blue-600" />;
            case 'Storing to Destinations':
                return <UploadCloud className="h-4 w-4 text-blue-600" />;
            case 'Running':
                return <Clock className="h-4 w-4 text-blue-600" />;
            case 'Partially Failed':
                return <AlertTriangle className="h-4 w-4 text-yellow-600" />;
            case 'Failed':
                return <AlertTriangle className="h-4 w-4 text-red-600" />;
            case 'Pending':
            default:
                return <Clock className="h-4 w-4 text-gray-600" />;
        }
    };

    const formatShortDate = (dateString: string | null) => {
        if (!dateString) return 'Never';
        return new Date(dateString).toLocaleTimeString();
    };

    const formatError = (error: unknown) => {
        if (typeof error === 'string') {
            return error;
        }

        if (typeof error === 'object' && error !== null) {
            const e = error as Record<string, unknown>;
            if (e.message) {
                let formattedError = `Error: ${String(e.message)}`;

                if (e.file && e.line) {
                    formattedError += `\nFile: ${String(e.file)}:${String(e.line)}`;
                }

                if (e.code && e.code !== 0) {
                    formattedError += `\nCode: ${String(e.code)}`;
                }

                if (e.context) {
                    formattedError += `\nContext: ${JSON.stringify(e.context, null, 2)}`;
                }

                return formattedError;
            }

            return JSON.stringify(error, null, 2);
        }

        return String(error);
    };

    const formatWarning = (warning: unknown) => {
        if (typeof warning === 'string') {
            return warning;
        }

        if (typeof warning === 'object' && warning !== null) {
            const w = warning as Record<string, unknown>;
            if (w.message) {
                return String(w.message);
            }

            return JSON.stringify(warning, null, 2);
        }

        return String(warning);
    };

    const lockButton = shouldShowLockButton();

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={`Backup Log - ${backupLog.data_source?.name ?? backupLog.id}`} />

            <div className="mt-4 flex flex-1 flex-col gap-4 p-4 pt-0">
                <div className="mx-4">
                    <div className="mb-4">
                        <Link href={backupLogsIndex.url()}>
                            <Button variant="outline" size="sm">
                                <ArrowLeft className="mr-2 h-4 w-4" />
                                Back to Logs
                            </Button>
                        </Link>
                    </div>

                    {/* General Error Banner */}
                    {generalErrors.length > 0 && (
                        <div className="mb-4 space-y-2">
                            {generalErrors.map((error, index) => (
                                <Alert key={index} variant="destructive">
                                    <XCircle className="h-4 w-4" />
                                    <AlertDescription>{error}</AlertDescription>
                                </Alert>
                            ))}
                        </div>
                    )}

                    <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
                        <div>
                            <h1 className="text-2xl font-bold">Backup Details</h1>
                            <p className="text-muted-foreground">
                                {backupLog.data_source?.name} -{' '}
                                {format(new Date(backupLog.created_at), 'd MMMM y')},{' '}
                                {formatShortDate(backupLog.created_at)}
                            </p>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                            {(backupLog.status === 'Failed' || backupLog.status === 'Partially Failed') && (
                                <Button
                                    variant="secondary"
                                    onClick={() => router.post(retryBackupLog(backupLog.id).url)}
                                >
                                    <RefreshCw className="mr-2 h-4 w-4" />
                                    Retry
                                </Button>
                            )}

                            {/* Lock/Unlock Button */}
                            {lockButton.show && (
                                <Button
                                    variant={lockButton.isLocking ? 'outline' : 'secondary'}
                                    onClick={() => openLockDialog(lockButton.isLocking)}
                                >
                                    {lockButton.isLocking ? (
                                        <>
                                            <Lock className="mr-2 h-4 w-4" />
                                            Lock Backup
                                        </>
                                    ) : (
                                        <>
                                            <Unlock className="mr-2 h-4 w-4" />
                                            Unlock Backup
                                        </>
                                    )}
                                </Button>
                            )}

                            {backupLog.files && backupLog.files.length > 0 && (
                                <>
                                    {backupLog.files.length === 1 && (
                                        <>
                                            <Button
                                                onClick={() => downloadIndividualFile(backupLog.files![0])}
                                                disabled={!backupLog.files[0].can_download}
                                                title={
                                                    !backupLog.files[0].can_download
                                                        ? 'Downloads are only available for S3-compatible destinations'
                                                        : 'Download backup'
                                                }
                                            >
                                                <Download className="mr-2 h-4 w-4" />
                                                Download
                                            </Button>
                                            <Button
                                                variant="destructive"
                                                onClick={() => openIndividualDeleteDialog(backupLog.files![0])}
                                                disabled={backupLog.locked}
                                            >
                                                <Trash2 className="mr-2 h-4 w-4" />
                                                Delete File
                                            </Button>
                                        </>
                                    )}
                                    {backupLog.files.length > 1 && (
                                        <p className="text-sm text-muted-foreground">
                                            Multiple files available (see Files section below)
                                        </p>
                                    )}
                                </>
                            )}
                        </div>
                    </div>

                    <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                        {/* Overview */}
                        <div className="lg:col-span-2">
                            <Card>
                                <CardHeader>
                                    <CardTitle className="flex items-center gap-2">
                                        <Database className="h-5 w-5" />
                                        Backup Overview
                                    </CardTitle>
                                </CardHeader>
                                <CardContent className="space-y-4">
                                    <div className="grid grid-cols-2 gap-4">
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Status</p>
                                            <Badge variant={getStatusVariant(backupLog.status)}>
                                                {backupLog.status}
                                            </Badge>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Type</p>
                                            <Badge
                                                variant={
                                                    normalizeType(backupLog.type) === 'Manual'
                                                        ? 'default'
                                                        : 'secondary'
                                                }
                                            >
                                                {normalizeType(backupLog.type)}
                                            </Badge>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">File Size</p>
                                            <p className="text-sm">{backupLog.human_size || 'Unknown'}</p>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Duration</p>
                                            <p className="text-sm">{backupLog.human_duration || 'N/A'}</p>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Files Count</p>
                                            <p className="text-sm">{backupLog.files?.length || 0} file(s)</p>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Files Status</p>
                                            <Badge
                                                variant={
                                                    backupLog.files && backupLog.files.length > 0
                                                        ? 'default'
                                                        : 'secondary'
                                                }
                                            >
                                                {backupLog.files && backupLog.files.length > 0
                                                    ? 'Available'
                                                    : 'No files'}
                                            </Badge>
                                        </div>
                                        <div>
                                            <p className="text-sm font-medium text-muted-foreground">Lock Status</p>
                                            <Badge variant={backupLog.locked ? 'secondary' : 'outline'}>
                                                {backupLog.locked ? (
                                                    <>
                                                        <Lock className="mr-1 h-3 w-3" />
                                                        Locked
                                                    </>
                                                ) : (
                                                    <>
                                                        <Unlock className="mr-1 h-3 w-3" />
                                                        Unlocked
                                                    </>
                                                )}
                                            </Badge>
                                        </div>
                                        <div />
                                    </div>
                                </CardContent>
                            </Card>

                            {/* Timeline */}
                            {backupLog.timelines && backupLog.timelines.length > 0 && (
                                <Card className="mt-6">
                                    <CardHeader>
                                        <CardTitle className="flex items-center justify-between">
                                            <div className="flex items-center gap-2">
                                                <Clock className="h-5 w-5" />
                                                Backup Timeline
                                            </div>
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                onClick={() => setShowDetails(!showDetails)}
                                            >
                                                {showDetails ? (
                                                    <EyeOff className="h-5 w-5" />
                                                ) : (
                                                    <Eye className="h-5 w-5" />
                                                )}
                                            </Button>
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent>
                                        <div className="space-y-4">
                                            {backupLog.timelines.map((timeline, index) => (
                                                <div key={timeline.id} className="flex items-start gap-3">
                                                    <div className="flex flex-col items-center">
                                                        {getTimelineIcon(timeline.status)}
                                                        {index < backupLog.timelines!.length - 1 && (
                                                            <div className="mt-2 h-8 w-px bg-border" />
                                                        )}
                                                    </div>
                                                    <div className="min-w-0 flex-1">
                                                        <div className="flex flex-wrap items-center gap-2">
                                                            <Badge variant={getStatusVariant(timeline.status)}>
                                                                {timeline.status}
                                                            </Badge>
                                                            <span className="text-sm text-muted-foreground">
                                                                {format(new Date(timeline.created_at), 'd MMMM y')},{' '}
                                                                {formatShortDate(timeline.created_at)}
                                                            </span>
                                                            {timeline.human_duration_from_previous && (
                                                                <span className="text-xs text-muted-foreground">
                                                                    (+{timeline.human_duration_from_previous})
                                                                </span>
                                                            )}
                                                        </div>
                                                        {showDetails &&
                                                            timeline.metadata &&
                                                            Object.keys(timeline.metadata).length > 0 && (
                                                                <pre className="mt-1 overflow-auto text-xs text-muted-foreground">
                                                                    {JSON.stringify(timeline.metadata, null, 2)}
                                                                </pre>
                                                            )}
                                                    </div>
                                                </div>
                                            ))}
                                        </div>
                                    </CardContent>
                                </Card>
                            )}

                            {/* Files */}
                            {backupLog.files && backupLog.files.length > 0 && (
                                <Card className="mt-6">
                                    <CardHeader>
                                        <CardTitle className="flex items-center gap-2">
                                            <HardDrive className="h-5 w-5" />
                                            Backup Files ({backupLog.files.length})
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent>
                                        <div className="space-y-4">
                                            {backupLog.files.map((file) => (
                                                <div
                                                    key={file.id}
                                                    className="flex items-center justify-between rounded-lg border p-3"
                                                >
                                                    <div className="min-w-0 flex-1">
                                                        <div className="mb-1 flex items-center gap-2">
                                                            <p className="truncate text-sm font-medium">
                                                                {file.filename}
                                                            </p>
                                                            <Badge variant="outline" className="text-xs">
                                                                {file.disk || 'local'}
                                                            </Badge>
                                                        </div>
                                                        <div className="flex items-center gap-4 text-xs text-muted-foreground">
                                                            <span>{file.human_size || 'Unknown size'}</span>
                                                        </div>
                                                        {file.path && (
                                                            <p className="mt-1 truncate font-mono text-xs text-muted-foreground">
                                                                {file.path}
                                                            </p>
                                                        )}
                                                    </div>
                                                    <div className="ml-4 flex items-center gap-2">
                                                        <Button
                                                            size="sm"
                                                            variant="outline"
                                                            onClick={() => downloadIndividualFile(file)}
                                                            disabled={!file.can_download}
                                                            title={
                                                                !file.can_download
                                                                    ? 'Downloads are only available for S3-compatible destinations'
                                                                    : 'Download backup'
                                                            }
                                                        >
                                                            <Download className="h-4 w-4" />
                                                        </Button>
                                                        <Button
                                                            size="sm"
                                                            variant="outline"
                                                            onClick={() => openIndividualDeleteDialog(file)}
                                                            disabled={backupLog.locked}
                                                        >
                                                            <Trash2 className="h-4 w-4 text-destructive" />
                                                        </Button>
                                                    </div>
                                                </div>
                                            ))}
                                        </div>
                                    </CardContent>
                                </Card>
                            )}
                        </div>

                        {/* Metadata & Errors */}
                        <div className="space-y-6">
                            {/* Data Source Info */}
                            <Card>
                                <CardHeader>
                                    <CardTitle className="flex items-center gap-2">
                                        <HardDrive className="h-5 w-5" />
                                        Data Source
                                    </CardTitle>
                                </CardHeader>
                                <CardContent className="space-y-2">
                                    <div>
                                        <p className="text-sm font-medium text-muted-foreground">Name</p>
                                        <p className="text-sm">{backupLog.data_source?.name}</p>
                                    </div>
                                    <div>
                                        <p className="text-sm font-medium text-muted-foreground">Database</p>
                                        <p className="text-sm">{backupLog.data_source?.database}</p>
                                    </div>
                                    <div>
                                        <p className="text-sm font-medium text-muted-foreground">Host</p>
                                        <p className="text-sm">
                                            {backupLog.data_source?.host}:{backupLog.data_source?.port}
                                        </p>
                                    </div>
                                </CardContent>
                            </Card>

                            {/* Metadata */}
                            {backupLog.metadata && Object.keys(backupLog.metadata).length > 0 && (
                                <Card>
                                    <CardHeader>
                                        <CardTitle>Metadata</CardTitle>
                                    </CardHeader>
                                    <CardContent>
                                        <pre className="overflow-auto text-xs">
                                            {JSON.stringify(backupLog.metadata, null, 2)}
                                        </pre>
                                    </CardContent>
                                </Card>
                            )}

                            {/* Warnings */}
                            {backupLog.warnings && backupLog.warnings.length > 0 && (
                                <Card>
                                    <CardHeader>
                                        <CardTitle className="flex items-center gap-2 text-yellow-600">
                                            <AlertTriangle className="h-5 w-5" />
                                            Warnings
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent>
                                        <div className="space-y-2">
                                            {backupLog.warnings.map((warning, index) => (
                                                <div
                                                    key={index}
                                                    className="whitespace-pre-wrap rounded border border-yellow-200 bg-yellow-50 p-2 text-sm"
                                                >
                                                    {formatWarning(warning)}
                                                </div>
                                            ))}
                                        </div>
                                    </CardContent>
                                </Card>
                            )}

                            {/* Errors */}
                            {backupLog.errors && backupLog.errors.length > 0 && (
                                <Card>
                                    <CardHeader>
                                        <CardTitle className="flex items-center gap-2 text-red-600">
                                            <AlertTriangle className="h-5 w-5" />
                                            Errors
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent>
                                        <div className="space-y-2">
                                            {backupLog.errors.map((error, index) => (
                                                <div
                                                    key={index}
                                                    className="whitespace-pre-wrap rounded border border-red-200 bg-red-50 p-2 text-sm"
                                                >
                                                    {formatError(error)}
                                                </div>
                                            ))}
                                        </div>
                                    </CardContent>
                                </Card>
                            )}
                        </div>
                    </div>
                </div>
            </div>

            {/* Delete Confirmation Dialog */}
            <AlertDialog open={deleteDialogOpen} onOpenChange={setDeleteDialogOpen}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>Delete Backup File</AlertDialogTitle>
                        <AlertDialogDescription className="whitespace-pre-wrap">
                            Are you sure you want to delete this backup file? The file will be permanently deleted.
                            {'\n'}Data Source: {backupLog.data_source?.name}
                            {'\n'}Disk: {fileToDelete?.disk}
                            {fileToDelete && `\nFile: ${fileToDelete.path}`}
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel onClick={closeDeleteDialog} disabled={isDeleting}>
                            Cancel
                        </AlertDialogCancel>
                        <AlertDialogAction
                            onClick={confirmDeleteBackupFile}
                            disabled={isDeleting}
                            className="bg-red-600 text-white hover:bg-red-700 dark:bg-red-500 dark:hover:bg-red-600"
                        >
                            {isDeleting ? 'Deleting...' : 'Delete File'}
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>

            {/* Lock/Unlock Confirmation Dialog */}
            <Dialog open={lockDialogOpen} onOpenChange={setLockDialogOpen}>
                <DialogContent>
                    <DialogHeader>
                        <DialogTitle className="flex items-center gap-2">
                            {form.data.locked ? (
                                <>
                                    <Lock className="h-5 w-5" />
                                    Lock Backup
                                </>
                            ) : (
                                <>
                                    <Unlock className="h-5 w-5" />
                                    Unlock Backup
                                </>
                            )}
                        </DialogTitle>
                        <DialogDescription>
                            {form.data.locked
                                ? 'Review the benefits of locking this backup and confirm the action below.'
                                : 'Warning: Unlocking this backup will allow files to be deleted. Review the implications below.'}
                        </DialogDescription>
                    </DialogHeader>

                    <div className="space-y-4">
                        {form.data.locked ? (
                            <div className="space-y-3">
                                <p>
                                    <strong>Benefits of locking this backup:</strong>
                                </p>
                                <ul className="list-inside list-disc space-y-1 text-sm">
                                    <li>Prevents accidental deletion of backup files</li>
                                    <li>Protects important backup data from being removed</li>
                                    <li>Ensures backup retention for compliance or recovery needs</li>
                                    <li>Provides an extra layer of security for critical backups</li>
                                </ul>
                                <p className="text-sm">
                                    Once locked, you can only delete backup files by unlocking this backup first.
                                </p>
                            </div>
                        ) : (
                            <div className="space-y-3">
                                <p className="font-medium text-amber-600">
                                    <strong>Warning:</strong> Unlocking this backup will allow files to be deleted.
                                </p>
                                <ul className="list-inside list-disc space-y-1 text-sm text-muted-foreground">
                                    <li>Backup files will no longer be protected from deletion</li>
                                    <li>Anyone with access can delete the backup files</li>
                                    <li>This action removes the safety lock on this backup log</li>
                                </ul>
                                <p className="text-sm">
                                    Only unlock if you intend to manage or delete the backup files.
                                </p>
                            </div>
                        )}

                        <div>
                            <Label htmlFor="log_id">Verify Backup Log ID</Label>
                            <Input
                                id="log_id"
                                type="text"
                                placeholder={`Enter backup log ID: ${backupLog.id}`}
                                value={form.data.log_id}
                                onChange={(e) => form.setData('log_id', e.target.value)}
                                className={form.errors.log_id ? 'mt-2 border-red-500' : 'mt-2'}
                            />
                            {form.errors.log_id && (
                                <p className="mt-1 text-sm text-red-600">{form.errors.log_id}</p>
                            )}
                            <p className="mt-1 text-xs text-muted-foreground">
                                You can copy this ID from the URL
                            </p>
                        </div>

                        {generalErrors.length > 0 && (
                            <div className="space-y-2">
                                {generalErrors.map((error, index) => (
                                    <Alert key={index} variant="destructive">
                                        <XCircle className="h-4 w-4" />
                                        <AlertDescription>{error}</AlertDescription>
                                    </Alert>
                                ))}
                            </div>
                        )}
                    </div>

                    <DialogFooter>
                        <Button
                            type="button"
                            variant="outline"
                            onClick={closeLockDialog}
                            disabled={form.processing}
                        >
                            Cancel
                        </Button>
                        <Button
                            type="button"
                            onClick={handleLockSubmit}
                            disabled={form.processing}
                            variant={form.data.locked ? 'default' : 'destructive'}
                        >
                            {form.processing
                                ? 'Processing...'
                                : form.data.locked
                                  ? 'Lock Backup'
                                  : 'Unlock Backup'}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </AppLayout>
    );
}
