export interface SystemReleaseEntry {
    version: string;
    url?: string;
    notes?: string;
    published_at?: string;
}

export interface SystemUpdateStatus {
    enabled: boolean;
    current_version: string;
    latest_version: string;
    update_available: boolean;
    is_dev: boolean;
    can_self_update: boolean;
    unsupported_reason?: string;
    process_manager?: 'supervisor' | 'systemd' | 'standalone' | string;
    manual_worker_restart_required?: boolean;
    restart_notice?: string;
    release_url?: string;
    release_notes?: string;
    published_at?: string;
    releases?: SystemReleaseEntry[];
    asset_name?: string;
    asset_size?: number;
    checked_at: string;
    error?: string;
}
