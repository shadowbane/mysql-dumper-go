import { Button } from '@/components/ui/button';
import { stopImpersonate } from '@/routes/user';
import { type SharedData } from '@/types';
import { router, usePage } from '@inertiajs/react';
import { AlertTriangle } from 'lucide-react';

export function ImpersonationBanner() {
    const { impersonating } = usePage<SharedData>().props;

    if (!impersonating?.active) {
        return null;
    }

    return (
        <div className="flex shrink-0 items-center justify-between gap-3 bg-amber-500 px-4 py-2 text-sm font-medium text-amber-950">
            <div className="flex items-center gap-2">
                <AlertTriangle className="h-4 w-4 shrink-0" />
                <span>
                    Impersonating{' '}
                    <strong>{impersonating.targetUser?.name}</strong>
                </span>
            </div>
            <Button
                size="sm"
                variant="secondary"
                onClick={() => router.post(stopImpersonate.url())}
            >
                Stop Impersonating
            </Button>
        </div>
    );
}
