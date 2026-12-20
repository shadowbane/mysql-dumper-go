import { type SVGAttributes, useId } from 'react';

export default function AppLogoIcon(props: SVGAttributes<SVGElement>) {
    const uid = useId().replace(/:/g, '');
    const bgId = `dbd-bg-${uid}`;
    const borderId = `dbd-border-${uid}`;
    const accentId = `dbd-accent-${uid}`;
    const cutoutId = `dbd-cutout-${uid}`;

    return (
        <svg {...props} viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg">
            <defs>
                <linearGradient id={bgId} x1="2" y1="0" x2="30" y2="32" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="#0f172a" />
                    <stop offset="100%" stopColor="#1e293b" />
                </linearGradient>
                <linearGradient id={borderId} x1="16" y1="0" x2="16" y2="32" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="#ffffff" stopOpacity="0.22" />
                    <stop offset="100%" stopColor="#ffffff" stopOpacity="0.05" />
                </linearGradient>
                <linearGradient id={accentId} x1="16" y1="15.5" x2="29" y2="29" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="#38bdf8" />
                    <stop offset="100%" stopColor="#2563eb" />
                </linearGradient>
                <mask id={cutoutId}>
                    <rect width="32" height="32" fill="#ffffff" />
                    <circle cx="22.25" cy="22.25" r="8.1" fill="#000000" />
                </mask>
            </defs>

            <rect
                x="0.5"
                y="0.5"
                width="31"
                height="31"
                rx="7.5"
                fill={`url(#${bgId})`}
                stroke={`url(#${borderId})`}
                strokeWidth="1"
            />

            <g mask={`url(#${cutoutId})`}>
                <path
                    d="M6 9.2A8.25 3 0 0 0 22.5 9.2V20.6C22.5 22.26 18.81 23.6 14.25 23.6C9.69 23.6 6 22.26 6 20.6V9.2Z"
                    fill="#f8fafc"
                    fillOpacity="0.08"
                />
                <path
                    d="M6 9.2V20.6C6 22.26 9.69 23.6 14.25 23.6C18.81 23.6 22.5 22.26 22.5 20.6V9.2"
                    stroke="#f8fafc"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                />
                <ellipse
                    cx="14.25"
                    cy="9.2"
                    rx="8.25"
                    ry="3"
                    fill="#f8fafc"
                    fillOpacity="0.16"
                    stroke="#f8fafc"
                    strokeWidth="2"
                />
                <path
                    d="M6 14.9C6 16.56 9.69 17.9 14.25 17.9C18.81 17.9 22.5 16.56 22.5 14.9"
                    stroke="#f8fafc"
                    strokeWidth="2"
                    strokeLinecap="round"
                />
            </g>

            <circle cx="22.25" cy="22.25" r="6.75" fill={`url(#${accentId})`} />
            <path d="M22.25 18.85V24.95" stroke="#ffffff" strokeWidth="2.1" strokeLinecap="round" />
            <path
                d="M19.55 22.55L22.25 25.3L24.95 22.55"
                stroke="#ffffff"
                strokeWidth="2.1"
                strokeLinecap="round"
                strokeLinejoin="round"
            />
        </svg>
    );
}
