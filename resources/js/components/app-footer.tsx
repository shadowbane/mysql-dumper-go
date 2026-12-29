import { index as settingsIndex } from '@/routes/settings';
import { type SharedData } from '@/types';
import { Link, usePage } from '@inertiajs/react';

export function AppFooter() {
    const { name, appVersion, auth } = usePage<SharedData>().props;
    const version = appVersion || 'dev';
    const displayVersion =
        version === 'dev' ? 'dev' : version.startsWith('v') ? version : `v${version}`;

    return (
        <footer className="mt-auto border-t border-border/60 px-6 py-3 text-xs text-muted-foreground">
            <div className="mx-auto flex w-full max-w-7xl items-center justify-between gap-4">
                <span>{name}</span>
                {auth?.user?.is_administrator ? (
                    <Link
                        href={settingsIndex.url()}
                        title="System Settings & Updates"
                        className="font-mono underline-offset-4 hover:text-foreground hover:underline"
                    >
                        {displayVersion}
                    </Link>
                ) : (
                    <span className="font-mono">{displayVersion}</span>
                )}
            </div>
        </footer>
    );
}
