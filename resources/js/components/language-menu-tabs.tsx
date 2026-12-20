import { cn } from '@/lib/utils';
import { update as updatePreferences } from '@/routes/preferences';
import { SharedData } from '@/types';
import { router, usePage } from '@inertiajs/react';
import axios from 'axios';
import { HTMLAttributes, useEffect, useState } from 'react';

export type Language = 'id' | 'en';

function IndonesiaFlag({ className }: { className?: string }) {
    return (
        <svg
            className={cn('h-3.5 w-5 shrink-0 overflow-hidden rounded-[2px] border border-neutral-300 shadow-xs dark:border-neutral-600', className)}
            viewBox="0 0 640 480"
            xmlns="http://www.w3.org/2000/svg"
        >
            <g fillRule="evenodd">
                <path fill="#e11d48" d="M0 0h640v240H0z" />
                <path fill="#ffffff" d="M0 240h640v240H0z" />
            </g>
        </svg>
    );
}

function USFlag({ className }: { className?: string }) {
    return (
        <svg
            className={cn('h-3.5 w-5 shrink-0 overflow-hidden rounded-[2px] border border-neutral-300 shadow-xs dark:border-neutral-600', className)}
            viewBox="0 0 640 480"
            xmlns="http://www.w3.org/2000/svg"
        >
            <g fillRule="evenodd">
                <path fill="#b91c1c" d="M0 0h640v480H0z" />
                <path
                    stroke="#ffffff"
                    strokeWidth="37"
                    d="M0 55.5h640M0 129.5h640M0 203.5h640M0 277.5h640M0 351.5h640M0 425.5h640"
                />
                <path fill="#1e3a8a" d="M0 0h260v258.5H0z" />
                <g fill="#ffffff">
                    <circle cx="30" cy="30" r="10" />
                    <circle cx="80" cy="30" r="10" />
                    <circle cx="130" cy="30" r="10" />
                    <circle cx="180" cy="30" r="10" />
                    <circle cx="230" cy="30" r="10" />
                    <circle cx="55" cy="65" r="10" />
                    <circle cx="105" cy="65" r="10" />
                    <circle cx="155" cy="65" r="10" />
                    <circle cx="205" cy="65" r="10" />
                    <circle cx="30" cy="100" r="10" />
                    <circle cx="80" cy="100" r="10" />
                    <circle cx="130" cy="100" r="10" />
                    <circle cx="180" cy="100" r="10" />
                    <circle cx="230" cy="100" r="10" />
                    <circle cx="55" cy="135" r="10" />
                    <circle cx="105" cy="135" r="10" />
                    <circle cx="155" cy="135" r="10" />
                    <circle cx="205" cy="135" r="10" />
                    <circle cx="30" cy="170" r="10" />
                    <circle cx="80" cy="170" r="10" />
                    <circle cx="130" cy="170" r="10" />
                    <circle cx="180" cy="170" r="10" />
                    <circle cx="230" cy="170" r="10" />
                    <circle cx="55" cy="205" r="10" />
                    <circle cx="105" cy="205" r="10" />
                    <circle cx="155" cy="205" r="10" />
                    <circle cx="205" cy="205" r="10" />
                    <circle cx="30" cy="235" r="10" />
                    <circle cx="80" cy="235" r="10" />
                    <circle cx="130" cy="235" r="10" />
                    <circle cx="180" cy="235" r="10" />
                    <circle cx="230" cy="235" r="10" />
                </g>
            </g>
        </svg>
    );
}

const languages = [
    {
        code: 'id' as Language,
        label: 'Indonesia',
        Flag: IndonesiaFlag,
    },
    {
        code: 'en' as Language,
        label: 'English',
        Flag: USFlag,
    },
];

export default function LanguageMenuTabs({
    className = '',
    ...props
}: HTMLAttributes<HTMLDivElement>) {
    const { props: pageProps } = usePage<SharedData>();
    const userLang = (pageProps.auth?.user?.settings as Record<string, any> | undefined)?.lang;

    const [currentLocale, setCurrentLocale] = useState<Language>(() => {
        if (typeof window !== 'undefined') {
            const saved = localStorage.getItem('locale') as Language | null;
            if (saved && (saved === 'id' || saved === 'en')) return saved;
        }
        return (userLang as Language) || (pageProps.locale as Language) || 'id';
    });

    useEffect(() => {
        if (userLang && (userLang === 'id' || userLang === 'en')) {
            setCurrentLocale(userLang);
            localStorage.setItem('locale', userLang);
        }
    }, [userLang]);

    const setCookie = (name: string, value: string, days = 365) => {
        if (typeof document === 'undefined') return;
        const maxAge = days * 24 * 60 * 60;
        document.cookie = `${name}=${value};path=/;max-age=${maxAge};SameSite=Lax`;
    };

    const handleSelectLanguage = (lang: Language) => {
        if (lang === currentLocale) return;

        setCurrentLocale(lang);
        localStorage.setItem('locale', lang);
        setCookie('locale', lang);

        axios
            .put(updatePreferences.url(), { lang })
            .catch(() => {})
            .finally(() => {
                router.reload();
            });
    };

    return (
        <div
            className={cn('flex flex-col space-y-1 px-2 py-1.5', className)}
            {...props}
        >
            <p className="mb-1 px-1 text-xs font-medium text-neutral-500 dark:text-neutral-400">
                Language
            </p>
            <div className="flex justify-between gap-2">
                {languages.map(({ code, label, Flag }) => {
                    const isActive = currentLocale === code;
                    return (
                        <button
                            key={code}
                            type="button"
                            onClick={() => handleSelectLanguage(code)}
                            className={cn(
                                'flex flex-1 items-center justify-center gap-2 rounded-md px-2 py-2 text-xs font-medium transition-colors border',
                                isActive
                                    ? 'bg-neutral-100 text-neutral-900 border-neutral-300 dark:bg-neutral-800 dark:text-neutral-100 dark:border-neutral-700 font-semibold shadow-xs'
                                    : 'text-neutral-500 hover:bg-neutral-100 hover:text-neutral-900 border-transparent dark:text-neutral-400 dark:hover:bg-neutral-800 dark:hover:text-neutral-100',
                            )}
                        >
                            <Flag />
                            <span>{label}</span>
                        </button>
                    );
                })}
            </div>
        </div>
    );
}
