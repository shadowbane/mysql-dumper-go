/**
 * Log level types matching Laravel's RFC 5424 levels.
 */
export type LogLevel = 'emergency' | 'alert' | 'critical' | 'error' | 'warning' | 'notice' | 'info' | 'debug';

/**
 * Log file metadata.
 */
export interface LogFile {
    name: string;
    path: string;
    size: number;
    sizeFormatted: string;
    lastModified: string;
    lastModifiedFormatted: string;
}

/**
 * Parsed log entry.
 */
export interface LogEntry {
    index: number;
    timestamp: string;
    environment: string;
    level: LogLevel;
    message: string;
    context: string | null;
    stackTrace: string | null;
    exceptionClass: string | null;
}

/**
 * Log level counts for a file.
 */
export interface LogLevelCounts {
    emergency: number;
    alert: number;
    critical: number;
    error: number;
    warning: number;
    notice: number;
    info: number;
    debug: number;
}

/**
 * Log viewer filters.
 */
export interface LogFilters {
    level: string | null;
    search: string | null;
    sort: 'asc' | 'desc';
    per_page: number;
}

/**
 * Log level configuration for UI display.
 */
export interface LogLevelConfig {
    value: LogLevel;
    label: string;
    bgColor: string;
    textColor: string;
    darkBgColor: string;
    darkTextColor: string;
}

/**
 * Log level configurations for all levels.
 */
export const LOG_LEVEL_CONFIGS: LogLevelConfig[] = [
    { value: 'emergency', label: 'Emergency', bgColor: 'bg-red-900', textColor: 'text-white', darkBgColor: 'dark:bg-red-900', darkTextColor: 'dark:text-white' },
    { value: 'alert', label: 'Alert', bgColor: 'bg-red-700', textColor: 'text-white', darkBgColor: 'dark:bg-red-700', darkTextColor: 'dark:text-white' },
    { value: 'critical', label: 'Critical', bgColor: 'bg-red-600', textColor: 'text-white', darkBgColor: 'dark:bg-red-600', darkTextColor: 'dark:text-white' },
    { value: 'error', label: 'Error', bgColor: 'bg-red-500', textColor: 'text-white', darkBgColor: 'dark:bg-red-500', darkTextColor: 'dark:text-white' },
    { value: 'warning', label: 'Warning', bgColor: 'bg-amber-500', textColor: 'text-black', darkBgColor: 'dark:bg-amber-500', darkTextColor: 'dark:text-black' },
    { value: 'notice', label: 'Notice', bgColor: 'bg-blue-500', textColor: 'text-white', darkBgColor: 'dark:bg-blue-500', darkTextColor: 'dark:text-white' },
    { value: 'info', label: 'Info', bgColor: 'bg-sky-500', textColor: 'text-white', darkBgColor: 'dark:bg-sky-500', darkTextColor: 'dark:text-white' },
    { value: 'debug', label: 'Debug', bgColor: 'bg-gray-500', textColor: 'text-white', darkBgColor: 'dark:bg-gray-500', darkTextColor: 'dark:text-white' },
];

/**
 * Get log level config by level name.
 */
export function getLogLevelConfig(level: LogLevel): LogLevelConfig {
    return LOG_LEVEL_CONFIGS.find((config) => config.value === level) ?? LOG_LEVEL_CONFIGS[LOG_LEVEL_CONFIGS.length - 1];
}
