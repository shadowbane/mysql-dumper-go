export type DestinationDriver = 'local' | 's3' | 'sftp';

export interface DestinationConfig {
    // Local & SFTP root
    root?: string;

    // S3
    bucket?: string;
    region?: string;
    endpoint?: string;
    url?: string;
    use_path_style_endpoint?: boolean;

    // SFTP (SSH key authentication only)
    host?: string;
    port?: number;
    username?: string;
}

export interface BackupDestination {
    id: string;
    name: string;
    driver: DestinationDriver;
    disk: string;
    path: string;
    is_active: boolean;
    config: DestinationConfig | null;
    has_secrets: boolean;
    created_at: string;
    updated_at: string;
}
