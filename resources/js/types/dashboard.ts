export interface Quote {
    message: string;
    author: string;
}

export interface SystemInfo {
    laravelVersion: string;
    phpVersion: string;
}

export interface DashboardProps {
    userName: string;
    quote: Quote;
    isSystemAdmin: boolean;
    systemInfo: SystemInfo;
}
