export interface BackupFile {
    id: string;
    filename: string;
    path: string;
    disk: string;
    label: string | null;
    mime_type: string | null;
    size_bytes: number;
    human_size: string;
    can_download?: boolean;
    hash: string | null;
    created_at: string;
    deleted_at: string | null;
}

export interface BackupLogTimeline {
    id: number;
    backup_log_id: string;
    status: string;
    metadata: Record<string, unknown> | null;
    created_at: string;
    updated_at: string;
    duration_from_previous?: number | null;
    human_duration_from_previous?: string;
}

export interface DataSource {
    id: string;
    name: string;
    host: string;
    port: number;
    database: string;
    username: string;
    is_active: boolean;
    skipped_tables: string[] | null;
    structure_only: string[] | null;
    created_at: string;
    updated_at: string;
    latest_backup_log?: BackupLog | null;
    is_backup_healthy?: boolean;
}

export interface BackupLog {
    id: string;
    data_source_id: string;
    schedule_id: string | null;
    status:
        | 'Pending'
        | 'Running'
        | 'Backup Ready'
        | 'Storing to Destinations'
        | 'Completed'
        | 'Partially Failed'
        | 'Failed';
    type: 'Manual' | 'Automated' | 'manual' | 'automated';
    disk: string | null;
    filename: string | null;
    file_path: string | null;
    file_size: number | null;
    file_deleted_at: string | null;
    warnings: Array<Record<string, unknown>> | null;
    errors: Array<Record<string, unknown>> | null;
    metadata: Record<string, unknown> | null;
    locked: boolean;
    started_at: string | null;
    completed_at: string | null;
    created_at: string;
    updated_at: string;
    data_source?: DataSource;
    timelines?: BackupLogTimeline[];
    files?: BackupFile[];
    human_size?: string;
    human_duration?: string;
    is_file_available?: boolean;
}

export interface Schedule {
    id: string;
    name: string;
    description: string | null;
    hour: number;
    minute: number;
    days_of_week: number[];
    is_active: boolean;
    last_run_at: string | null;
    created_at: string;
    updated_at: string;
    human_days?: string;
    human_time?: string;
    next_run_at?: string | null;
    data_sources_count?: number;
    data_sources?: DataSource[];
    backup_logs?: BackupLog[];
}

export interface DashboardStats {
    totalDataSources: { count: number; comparison: number };
    storageUsed: { count: string; comparison: number };
    backupsThisMonth: { count: number; comparison: number };
    recentFailures: { count: number };
}

export interface WorkflowStepInfo {
    name: string;
    kind: string;
    status: string;
    attempts?: number;
    error?: string;
    started_at?: string;
    finished_at?: string;
}

export interface WorkflowInfo {
    id: string;
    name: string;
    status: string;
    error?: string;
    steps?: WorkflowStepInfo[];
}
