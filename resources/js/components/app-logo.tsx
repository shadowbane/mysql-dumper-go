import { type SharedData } from '@/types';
import { usePage } from '@inertiajs/react';

import AppLogoIcon from './app-logo-icon';

export default function AppLogo() {
    const { name } = usePage<SharedData>().props;

    return (
        <>
            <AppLogoIcon className="size-8 shrink-0 rounded-lg shadow-xs" />
            <div className="ml-1.5 grid flex-1 text-left text-sm leading-tight">
                <span className="truncate font-semibold tracking-tight">{name}</span>
                <span className="truncate text-[11px] font-normal text-muted-foreground">
                    Backup Vault
                </span>
            </div>
        </>
    );
}
