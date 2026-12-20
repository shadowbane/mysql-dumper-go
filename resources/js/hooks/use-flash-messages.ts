import { FlashMessages } from '@/types';
import { usePage } from '@inertiajs/react';
import { useEffect, useRef } from 'react';
import { toast } from 'sonner';

export function useFlashMessages() {
    const { flash } = usePage().props;
    const lastFlash = useRef<FlashMessages | undefined>(null);

    useEffect(() => {
        // Prevent double toast in StrictMode by ensuring we only process a flash object once
        if (lastFlash.current === flash && flash !== null) return;
        lastFlash.current = flash;

        if (flash?.success) toast.success(flash.success);
        if (flash?.error) toast.error(flash.error);
        if (flash?.warning) toast.warning(flash.warning);
        if (flash?.info) toast.info(flash.info);
    }, [flash]);
}
