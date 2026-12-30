import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
    AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { Spinner } from '@/components/ui/spinner';
import { apply as applySystemUpdate, show as showSystemUpdate } from '@/routes/system-update';
import { type SystemReleaseEntry, type SystemUpdateStatus } from '@/types/system-update';
import axios from 'axios';
import { format, isValid, parseISO } from 'date-fns';
import {
    AlertTriangle,
    ArrowUpCircle,
    CheckCircle2,
    ChevronDown,
    ExternalLink,
    RefreshCw,
} from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

const INLINE_TOKEN_PATTERN =
    '(\\[[^\\]]+\\]\\(https?:\\/\\/[^\\s)]+\\)|https?:\\/\\/[^\\s]+|\\*\\*[^*]+\\*\\*|`[^`]+`)';

function renderInlineMarkdown(text: string, depth = 0): ReactNode[] {
    if (depth > 4) {
        return [text];
    }

    const tokenRe = new RegExp(INLINE_TOKEN_PATTERN, 'g');
    const parts: ReactNode[] = [];
    let lastIndex = 0;
    let match: RegExpExecArray | null;

    while ((match = tokenRe.exec(text)) !== null) {
        if (match.index > lastIndex) {
            parts.push(text.slice(lastIndex, match.index));
        }
        const token = match[0];
        const key = `${match.index}-${token.length}`;

        if (token.startsWith('[')) {
            const closeBracket = token.indexOf('](');
            const label = token.slice(1, closeBracket);
            const href = token.slice(closeBracket + 2, -1);
            parts.push(
                <a
                    key={key}
                    href={href}
                    target="_blank"
                    rel="noreferrer"
                    className="break-all text-primary underline underline-offset-2 hover:opacity-80"
                >
                    {renderInlineMarkdown(label, depth + 1)}
                </a>,
            );
        } else if (token.startsWith('http://') || token.startsWith('https://')) {
            const stripped = token.replace(/[.),;:!?]+$/, '');
            const trailing = token.slice(stripped.length);
            const compareMatch = /^https:\/\/github\.com\/[^/]+\/[^/]+\/compare\/([^\s?#]+)/.exec(stripped);
            parts.push(
                <a
                    key={key}
                    href={stripped}
                    target="_blank"
                    rel="noreferrer"
                    className="break-all text-primary underline underline-offset-2 hover:opacity-80"
                >
                    {compareMatch ? compareMatch[1] : stripped}
                </a>,
            );
            if (trailing) parts.push(trailing);
        } else if (token.startsWith('**') && token.endsWith('**')) {
            parts.push(
                <strong key={key} className="font-semibold text-foreground">
                    {renderInlineMarkdown(token.slice(2, -2), depth + 1)}
                </strong>,
            );
        } else if (token.startsWith('`') && token.endsWith('`')) {
            parts.push(
                <code
                    key={key}
                    className="rounded bg-muted px-1 py-0.5 font-mono text-[0.85em] font-normal text-foreground/90"
                >
                    {token.slice(1, -1)}
                </code>,
            );
        } else {
            parts.push(token);
        }

        lastIndex = tokenRe.lastIndex;
    }

    if (lastIndex < text.length) {
        parts.push(text.slice(lastIndex));
    }
    return parts;
}

function formatReleaseDate(iso?: string): string | null {
    if (!iso) return null;
    const parsed = parseISO(iso);
    if (!isValid(parsed)) return null;
    return format(parsed, 'MMM d, yyyy');
}

function getCategoryBadgeClass(title: string): string {
    const normalized = title.trim().toLowerCase();
    if (normalized === 'added') {
        return 'border-emerald-500/25 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400';
    }
    if (normalized === 'fixed') {
        return 'border-amber-500/25 bg-amber-500/10 text-amber-700 dark:text-amber-400';
    }
    if (normalized === 'changed') {
        return 'border-sky-500/25 bg-sky-500/10 text-sky-700 dark:text-sky-400';
    }
    if (normalized === 'removed') {
        return 'border-rose-500/25 bg-rose-500/10 text-rose-700 dark:text-rose-400';
    }
    if (normalized === 'security') {
        return 'border-red-500/25 bg-red-500/10 text-red-700 dark:text-red-400';
    }
    if (normalized === 'deprecated') {
        return 'border-zinc-500/25 bg-zinc-500/10 text-zinc-700 dark:text-zinc-400';
    }
    return 'border-border bg-muted text-muted-foreground';
}

function splitChangelogItem(text: string): { title?: string; description: string } {
    const match = /^\*\*([^*]+?)(?::\*\*|\*\*\s*:)\s+([\s\S]+)$/.exec(text);
    if (!match) {
        return { description: text };
    }
    return {
        title: match[1].trim(),
        description: match[2].trim(),
    };
}

interface ParsedChangelogItem {
    text: string;
    children: string[];
}

interface ParsedChangelogSection {
    heading?: string;
    items: ParsedChangelogItem[];
    paragraphs: string[];
}

function parseChangelogSections(notes: string): ParsedChangelogSection[] {
    const lines = notes.replace(/\r\n/g, '\n').split('\n');
    const sections: ParsedChangelogSection[] = [];
    let current: ParsedChangelogSection = { items: [], paragraphs: [] };

    const pushCurrent = () => {
        if (current.heading || current.items.length > 0 || current.paragraphs.length > 0) {
            sections.push(current);
        }
    };

    for (const rawLine of lines) {
        const trimmed = rawLine.trim();
        if (!trimmed) {
            continue;
        }
        if (trimmed.startsWith('### ') || trimmed.startsWith('## ')) {
            pushCurrent();
            const heading = trimmed.startsWith('### ') ? trimmed.slice(4) : trimmed.slice(3);
            current = { heading: heading.trim(), items: [], paragraphs: [] };
            continue;
        }
        const indentedBulletMatch = /^\s{2,}[-*]\s+(.+)$/.exec(rawLine);
        if (indentedBulletMatch && current.items.length > 0) {
            current.items[current.items.length - 1].children.push(indentedBulletMatch[1].trim());
            continue;
        }
        if (trimmed.startsWith('- ') || trimmed.startsWith('* ')) {
            current.items.push({ text: trimmed.slice(2).trim(), children: [] });
            continue;
        }
        current.paragraphs.push(trimmed);
    }
    pushCurrent();
    return sections;
}

function ChangelogEntryBody({ notes }: { notes?: string }) {
    if (!notes || !notes.trim()) {
        return <p className="text-xs italic text-muted-foreground">No release notes provided.</p>;
    }

    const sections = parseChangelogSections(notes);
    if (sections.length === 0) {
        return <p className="text-xs italic text-muted-foreground">No release notes provided.</p>;
    }

    return (
        <div className="space-y-4">
            {sections.map((section, sIdx) => (
                <div key={`sec-${sIdx}`} className="space-y-2.5">
                    {section.heading && (
                        <div>
                            <span
                                className={`inline-flex items-center rounded-md border px-2 py-0.5 text-[11px] font-medium ${getCategoryBadgeClass(section.heading)}`}
                            >
                                {section.heading}
                            </span>
                        </div>
                    )}

                    {section.items.length > 0 && (
                        <ul className="space-y-3">
                            {section.items.map((item, iIdx) => {
                                const parsed = splitChangelogItem(item.text);
                                return (
                                    <li key={`item-${sIdx}-${iIdx}`} className="relative pl-4">
                                        <span
                                            aria-hidden="true"
                                            className="absolute top-2 left-0 h-1.5 w-1.5 rounded-full bg-muted-foreground/50"
                                        />
                                        {parsed.title ? (
                                            <div>
                                                <div className="text-[13px] font-medium leading-snug text-foreground">
                                                    {renderInlineMarkdown(parsed.title)}
                                                </div>
                                                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                                    {renderInlineMarkdown(parsed.description)}
                                                </p>
                                            </div>
                                        ) : (
                                            <div className="text-xs leading-relaxed text-muted-foreground">
                                                {renderInlineMarkdown(parsed.description)}
                                            </div>
                                        )}
                                        {item.children.length > 0 && (
                                            <ul className="mt-1.5 space-y-1 border-l border-border/70 pl-3">
                                                {item.children.map((child, cIdx) => (
                                                    <li
                                                        key={`child-${sIdx}-${iIdx}-${cIdx}`}
                                                        className="text-xs leading-relaxed text-muted-foreground"
                                                    >
                                                        {renderInlineMarkdown(child)}
                                                    </li>
                                                ))}
                                            </ul>
                                        )}
                                    </li>
                                );
                            })}
                        </ul>
                    )}

                    {section.paragraphs.map((para, pIdx) => (
                        <p
                            key={`para-${sIdx}-${pIdx}`}
                            className="text-xs leading-relaxed text-muted-foreground"
                        >
                            {renderInlineMarkdown(para)}
                        </p>
                    ))}
                </div>
            ))}
        </div>
    );
}

function ChangelogTimeline({
    releases,
    currentVersion,
    latestVersion,
}: {
    releases: SystemReleaseEntry[];
    currentVersion: string;
    latestVersion: string;
}) {
    return (
        <div className="mt-2 max-h-[28rem] overflow-y-auto rounded-lg border bg-card p-4">
            <div className="space-y-6">
                {releases.map((entry, idx) => {
                    const isLatest = entry.version === latestVersion;
                    const isInstalled =
                        Boolean(currentVersion) && entry.version === currentVersion;
                    const dateLabel = formatReleaseDate(entry.published_at);
                    const hasMore = idx < releases.length - 1;

                    return (
                        <div key={entry.version} className="relative pl-6">
                            {hasMore && (
                                <span
                                    aria-hidden="true"
                                    className="absolute top-3.5 -bottom-6 left-[5px] w-px bg-border"
                                />
                            )}
                            <span
                                aria-hidden="true"
                                className={`absolute top-1.5 left-0 h-2.5 w-2.5 rounded-full ${
                                    isLatest
                                        ? 'bg-primary ring-4 ring-primary/15'
                                        : 'border-2 border-muted-foreground/40 bg-card'
                                }`}
                            />

                            <div className="flex flex-wrap items-center justify-between gap-2 pb-2.5">
                                <div className="flex flex-wrap items-center gap-2">
                                    <span className="font-mono text-sm font-semibold text-foreground">
                                        {entry.version}
                                    </span>
                                    {isLatest && (
                                        <Badge variant="default" className="h-5 px-1.5 text-[10px]">
                                            Latest
                                        </Badge>
                                    )}
                                    {isInstalled && (
                                        <Badge variant="outline" className="h-5 px-1.5 text-[10px]">
                                            Installed
                                        </Badge>
                                    )}
                                    {dateLabel && (
                                        <span className="text-xs text-muted-foreground">
                                            {dateLabel}
                                        </span>
                                    )}
                                </div>

                                {entry.url && (
                                    <a
                                        href={entry.url}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="inline-flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground"
                                    >
                                        View on GitHub
                                        <ExternalLink className="h-3 w-3" />
                                    </a>
                                )}
                            </div>

                            <div className="border-t border-border/60 pt-3">
                                <ChangelogEntryBody notes={entry.notes} />
                            </div>
                        </div>
                    );
                })}
            </div>
        </div>
    );
}

function formatBytes(bytes?: number): string {
    if (!bytes || bytes <= 0) return '';
    const mb = bytes / (1024 * 1024);
    return `${mb.toFixed(1)} MB`;
}

export function SystemUpdateCard() {
    const [status, setStatus] = useState<SystemUpdateStatus | null>(null);
    const [loading, setLoading] = useState(true);
    const [checking, setChecking] = useState(false);
    const [updating, setUpdating] = useState(false);
    const [restarting, setRestarting] = useState(false);
    const [errorMsg, setErrorMsg] = useState<string | null>(null);
    const [notesOpen, setNotesOpen] = useState(false);
    const pollTimerRef = useRef<number | null>(null);

    const fetchStatus = useCallback(async (refresh = false) => {
        if (refresh) setChecking(true);
        setErrorMsg(null);
        try {
            const url = refresh
                ? showSystemUpdate.url({ query: { refresh: 1 } })
                : showSystemUpdate.url();
            const res = await axios.get<SystemUpdateStatus>(url);
            setStatus(res.data);
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.error
                    ? String(err.response.data.error)
                    : 'Unable to check GitHub Releases right now.';
            setErrorMsg(msg);
        } finally {
            setLoading(false);
            setChecking(false);
        }
    }, []);

    useEffect(() => {
        void fetchStatus(false);
        return () => {
            if (pollTimerRef.current !== null) {
                window.clearInterval(pollTimerRef.current);
            }
        };
    }, [fetchStatus]);

    const startRestartPoll = useCallback((targetVersion: string) => {
        setRestarting(true);
        const startedAt = Date.now();
        pollTimerRef.current = window.setInterval(async () => {
            if (Date.now() - startedAt > 90_000) {
                if (pollTimerRef.current !== null) {
                    window.clearInterval(pollTimerRef.current);
                }
                setRestarting(false);
                toast.info('Server restart is taking longer than expected. Try refreshing.');
                return;
            }
            try {
                const res = await axios.get<SystemUpdateStatus>(showSystemUpdate.url(), {
                    timeout: 3000,
                });
                if (res.data?.current_version === targetVersion) {
                    if (pollTimerRef.current !== null) {
                        window.clearInterval(pollTimerRef.current);
                    }
                    window.location.reload();
                }
            } catch {
                // Expected while the server is restarting.
            }
        }, 2000);
    }, []);

    const handleApplyUpdate = async () => {
        if (!status) return;
        setUpdating(true);
        setErrorMsg(null);
        try {
            const res = await axios.post<{
                from_version: string;
                to_version: string;
                restarting: boolean;
                manual_worker_restart_required?: boolean;
                restart_notice?: string;
            }>(applySystemUpdate.url());
            toast.success(
                `Updated to ${res.data.to_version}. Restarting application...`,
            );
            if (res.data.manual_worker_restart_required) {
                toast.warning(
                    'Standalone mode: remember to manually restart queue:work and schedule:work after the web server comes back up.',
                );
            }
            startRestartPoll(res.data.to_version);
        } catch (err: unknown) {
            const msg =
                axios.isAxiosError(err) && err.response?.data?.message
                    ? String(err.response.data.message)
                    : 'Self-update failed.';
            setErrorMsg(msg);
            toast.error(msg);
            setUpdating(false);
        }
    };

    return (
        <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-4 space-y-0 pb-3">
                <div className="space-y-1">
                    <CardTitle className="flex items-center gap-2 text-base">
                        <ArrowUpCircle className="h-4 w-4 text-muted-foreground" />
                        System Update
                        {status && (!status.enabled || !status.can_self_update) && (
                            <Badge variant="outline" className="text-xs font-normal text-muted-foreground">
                                {status.enabled ? 'Auto-update disabled' : 'Disabled'}
                            </Badge>
                        )}
                    </CardTitle>
                    <CardDescription>
                        Check GitHub Releases and apply verified binary + frontend updates in place.
                    </CardDescription>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => void fetchStatus(true)}
                        disabled={
                            loading ||
                            checking ||
                            updating ||
                            restarting ||
                            (status !== null && !status.enabled)
                        }
                    >
                        {checking ? (
                            <Spinner className="mr-1.5" />
                        ) : (
                            <RefreshCw className="mr-1.5 h-3.5 w-3.5" />
                        )}
                        Check for updates
                    </Button>

                    {status?.update_available &&
                        (status.can_self_update ? (
                            <AlertDialog>
                                <AlertDialogTrigger asChild>
                                    <Button
                                        type="button"
                                        size="sm"
                                        disabled={updating || restarting}
                                    >
                                        {updating || restarting ? (
                                            <Spinner className="mr-1.5" />
                                        ) : (
                                            <ArrowUpCircle className="mr-1.5 h-3.5 w-3.5" />
                                        )}
                                        {restarting
                                            ? 'Restarting...'
                                            : updating
                                              ? 'Updating...'
                                              : `Update to ${status.latest_version}`}
                                    </Button>
                                </AlertDialogTrigger>
                                <AlertDialogContent>
                                    <AlertDialogHeader>
                                        <AlertDialogTitle>
                                            Update to {status.latest_version}?
                                        </AlertDialogTitle>
                                        <AlertDialogDescription asChild>
                                            <div className="space-y-3 text-sm text-muted-foreground">
                                                <p>
                                                    This will download{' '}
                                                    <span className="font-mono">{status.asset_name}</span>
                                                    {status.asset_size
                                                        ? ` (${formatBytes(status.asset_size)})`
                                                        : ''}
                                                    , verify its SHA-256 checksum, run database
                                                    migrations, replace the running binary, and
                                                    restart the application.
                                                </p>
                                                {status.manual_worker_restart_required &&
                                                    status.restart_notice && (
                                                        <div className="flex items-start gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
                                                            <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                                                            <span>{status.restart_notice}</span>
                                                        </div>
                                                    )}
                                            </div>
                                        </AlertDialogDescription>
                                    </AlertDialogHeader>
                                    <AlertDialogFooter>
                                        <AlertDialogCancel>Cancel</AlertDialogCancel>
                                        <AlertDialogAction onClick={() => void handleApplyUpdate()}>
                                            Update & Restart
                                        </AlertDialogAction>
                                    </AlertDialogFooter>
                                </AlertDialogContent>
                            </AlertDialog>
                        ) : (
                            <Button type="button" size="sm" disabled title={status.unsupported_reason}>
                                <ArrowUpCircle className="mr-1.5 h-3.5 w-3.5" />
                                {`Update to ${status.latest_version}`}
                            </Button>
                        ))}
                </div>
            </CardHeader>

            <CardContent className="space-y-3 text-sm">
                {loading ? (
                    <div className="flex items-center gap-2 text-muted-foreground">
                        <Spinner />
                        Checking latest release...
                    </div>
                ) : errorMsg ? (
                    <div className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                        {errorMsg}
                    </div>
                ) : status ? (
                    <>
                        <div className="flex flex-wrap items-center gap-3">
                            <div>
                                <span className="text-muted-foreground">Current: </span>
                                <Badge variant="outline" className="font-mono">
                                    {status.current_version}
                                </Badge>
                            </div>
                            {status.latest_version && (
                                <div>
                                    <span className="text-muted-foreground">Latest: </span>
                                    <Badge
                                        variant={
                                            status.update_available ? 'default' : 'secondary'
                                        }
                                        className="font-mono"
                                    >
                                        {status.latest_version}
                                    </Badge>
                                </div>
                            )}
                            {!status.update_available && status.latest_version && (
                                <span className="inline-flex items-center gap-1 text-xs text-emerald-600 dark:text-emerald-400">
                                    <CheckCircle2 className="h-3.5 w-3.5" />
                                    Up to date
                                </span>
                            )}
                            {status.release_url && (
                                <a
                                    href={status.release_url}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="inline-flex items-center gap-1 text-xs text-muted-foreground underline-offset-4 hover:underline"
                                >
                                    Release notes
                                    <ExternalLink className="h-3 w-3" />
                                </a>
                            )}
                        </div>

                        {restarting && (
                            <div className="flex items-center gap-2 rounded-md border bg-muted/40 px-3 py-2 text-xs">
                                <Spinner />
                                Waiting for the restarted server to come back online...
                            </div>
                        )}

                        {status.can_self_update &&
                            status.manual_worker_restart_required &&
                            status.restart_notice && (
                                <div className="flex items-start gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
                                    <AlertTriangle className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                                    <span>{status.restart_notice}</span>
                                </div>
                            )}

                        {status.unsupported_reason && (
                            <div className="rounded-md border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
                                {status.unsupported_reason}
                            </div>
                        )}

                        {(() => {
                            const releases: SystemReleaseEntry[] =
                                status.releases && status.releases.length > 0
                                    ? status.releases
                                    : status.release_notes
                                      ? [
                                            {
                                                version: status.latest_version,
                                                url: status.release_url,
                                                notes: status.release_notes,
                                                published_at: status.published_at,
                                            },
                                        ]
                                      : [];

                            if (releases.length === 0) return null;

                            const countSuffix =
                                releases.length > 1 ? ` (${releases.length})` : '';

                            return (
                                <Collapsible open={notesOpen} onOpenChange={setNotesOpen}>
                                    <CollapsibleTrigger asChild>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            className="h-7 px-2 text-xs text-muted-foreground"
                                        >
                                            <ChevronDown
                                                className={`mr-1 h-3.5 w-3.5 transition-transform ${notesOpen ? 'rotate-180' : ''}`}
                                            />
                                            {notesOpen
                                                ? `Hide changelog${countSuffix}`
                                                : `Show changelog${countSuffix}`}
                                        </Button>
                                    </CollapsibleTrigger>
                                    <CollapsibleContent>
                                        <ChangelogTimeline
                                            releases={releases}
                                            currentVersion={status.current_version}
                                            latestVersion={status.latest_version}
                                        />
                                    </CollapsibleContent>
                                </Collapsible>
                            );
                        })()}
                    </>
                ) : null}
            </CardContent>
        </Card>
    );
}
