import { BaseModel } from './base-model';

export interface ActivityRequestDetail {
    ajax?: boolean;
    isJson?: boolean;
    wantsJson?: boolean;
    method?: string;
    secure?: boolean;
    url?: string;
    path?: string;
    query?: Record<string, unknown>;
}

export interface ActivityBrowserDetail {
    isMobile?: boolean;
    isTablet?: boolean;
    isDesktop?: boolean;
    isBot?: boolean;
    userAgent?: string;
    browserFamily?: string;
    browserVersion?: string;
    osFamily?: string;
    osVersion?: string;
    deviceFamily?: string;
    deviceVersion?: string;
}

export interface ActivityCauser {
    id: string;
    name: string;
}

export interface Activity extends BaseModel {
    log_name: string | null;
    description: string;
    subject_type: string | null;
    subject_id: string | null;
    causer_type: string | null;
    causer_id: string | null;
    event: string | null;
    properties: Record<string, unknown> | null;
    ip: string | null;
    browser_detail: ActivityBrowserDetail | null;
    request_detail: ActivityRequestDetail | null;
    batch_uuid: string | null;
    causer?: ActivityCauser | null;
}

export interface ActivityFilterUser {
    id: string;
    name: string;
}
