export interface BrowserDetail {
    isMobile: boolean;
    isTablet: boolean;
    isDesktop: boolean;
    isBot: boolean;
    userAgent: string;
    browserFamily: string;
    browserVersion: string;
    osFamily: string;
    osVersion: string;
    deviceFamily: string;
}

export interface ActivityLogRow {
    id: number;
    log_name: string | null;
    description: string;
    event: string | null;
    subject_type: string | null;
    subject_id: string | null;
    causer_type: string | null;
    causer_id: string | null;
    ip: string | null;
    browser_detail: BrowserDetail | null;
    properties: Record<string, unknown> | null;
    batch_uuid: string | null;
    created_at: string;
    updated_at: string;
    causer_name?: string;
    causer_email?: string;
}

export interface AuditLogUserOption {
    id: number;
    name: string;
    email: string;
}
