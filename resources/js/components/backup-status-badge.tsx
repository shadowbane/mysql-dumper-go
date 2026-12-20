import { Badge } from '@/components/ui/badge';
import {
    AlertTriangle,
    CheckCircle2,
    Clock,
    Loader2,
    PackageCheck,
    UploadCloud,
    XCircle,
} from 'lucide-react';

export function BackupStatusBadge({ status }: { status?: string | null }) {
    switch (status) {
        case 'Completed':
            return (
                <Badge className="gap-1 bg-emerald-100 text-emerald-800 hover:bg-emerald-100 dark:bg-emerald-950 dark:text-emerald-300">
                    <CheckCircle2 className="h-3 w-3" />
                    Completed
                </Badge>
            );
        case 'Partially Failed':
            return (
                <Badge className="gap-1 bg-amber-100 text-amber-800 hover:bg-amber-100 dark:bg-amber-950 dark:text-amber-300">
                    <AlertTriangle className="h-3 w-3" />
                    Partially Failed
                </Badge>
            );
        case 'Failed':
            return (
                <Badge variant="destructive" className="gap-1">
                    <XCircle className="h-3 w-3" />
                    Failed
                </Badge>
            );
        case 'Running':
            return (
                <Badge className="gap-1 bg-blue-100 text-blue-800 hover:bg-blue-100 dark:bg-blue-950 dark:text-blue-300">
                    <Loader2 className="h-3 w-3 animate-spin" />
                    Running
                </Badge>
            );
        case 'Backup Ready':
            return (
                <Badge className="gap-1 bg-indigo-100 text-indigo-800 hover:bg-indigo-100 dark:bg-indigo-950 dark:text-indigo-300">
                    <PackageCheck className="h-3 w-3" />
                    Backup Ready
                </Badge>
            );
        case 'Storing to Destinations':
            return (
                <Badge className="gap-1 bg-violet-100 text-violet-800 hover:bg-violet-100 dark:bg-violet-950 dark:text-violet-300">
                    <UploadCloud className="h-3 w-3" />
                    Storing
                </Badge>
            );
        case 'Pending':
            return (
                <Badge variant="secondary" className="gap-1">
                    <Clock className="h-3 w-3" />
                    Pending
                </Badge>
            );
        default:
            return <Badge variant="outline">No backups</Badge>;
    }
}
