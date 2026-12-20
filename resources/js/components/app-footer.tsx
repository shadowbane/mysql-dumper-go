import { type SharedData } from '@/types';
import { usePage } from '@inertiajs/react';

export function AppFooter() {
    const { name, appVersion } = usePage<SharedData>().props;
    const version = appVersion || 'dev';

    return (
        <footer className="mt-auto border-t border-border/60 px-6 py-3 text-xs text-muted-foreground">
            <div className="mx-auto flex w-full max-w-7xl items-center justify-between gap-4">
                <span>{name}</span>
                <span className="font-mono">
                    {version === 'dev' ? 'dev' : version.startsWith('v') ? version : `v${version}`}
                </span>
            </div>
        </footer>
    );
}
