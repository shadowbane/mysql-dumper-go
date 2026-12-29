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
import { type SystemUpdateStatus } from '@/types/system-update';
import axios from 'axios';
import {
    ArrowUpCircle,
    CheckCircle2,
    ChevronDown,
    ExternalLink,
    RefreshCw,
} from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';

const INLINE_TOKEN_RE = /(\[[^\]]+\]\(https?:\/\/[^\s)]+\)|https?:\/\/[^\s]+|\*\*[^*]+\*\*|`[^`]+`)/g;

function renderInlineMarkdown(text: string): ReactNode[] {
    const parts: ReactNode[] = [];
    let lastIndex = 0;
    let match: RegExpExecArray | null;
    INLINE_TOKEN_RE.lastIndex = 0;

    while ((match = INLINE_TOKEN_RE.exec(text)) !== null) {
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
                    {label}
                </a>,
            );
        } else if (token.startsWith('http://') || token.startsWith('https://')) {
            const stripped = token.replace(/[.),;:!?]+$/, '');
            const trailing = token.slice(stripped.length);
            parts.push(
                <a
                    key={key}
                    href={stripped}
                    target="_blank"
                    rel="noreferrer"
                    className="break-all text-primary underline underline-offset-2 hover:opacity-80"
                >
                    {stripped}
                </a>,
            );
            if (trailing) parts.push(trailing);
        } else if (token.startsWith('**') && token.endsWith('**')) {
            parts.push(
                <strong key={key} className="font-semibold text-foreground">
                    {token.slice(2, -2)}
                </strong>,
            );
        } else if (token.startsWith('`') && token.endsWith('`')) {
            parts.push(
                <code
                    key={key}
                    className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground"
                >
                    {token.slice(1, -1)}
                </code>,
            );
        } else {
            parts.push(token);
        }

        lastIndex = INLINE_TOKEN_RE.lastIndex;
    }

    if (lastIndex < text.length) {
        parts.push(text.slice(lastIndex));
    }
    return parts;
}

function ReleaseNotes({ notes }: { notes: string }) {
    const lines = notes.replace(/\r\n/g, '\n').split('\n');
    const blocks: ReactNode[] = [];
    let listItems: ReactNode[] = [];

    const flushList = (keyPrefix: string) => {
        if (listItems.length > 0) {
            blocks.push(
                <ul key={`ul-${keyPrefix}`} className="list-disc space-y-1 pl-5">
                    {listItems}
                </ul>,
            );
            listItems = [];
        }
    };

    lines.forEach((rawLine, idx) => {
        const line = rawLine.trim();
        if (!line) {
            flushList(String(idx));
            return;
        }
        if (line.startsWith('### ')) {
            flushList(String(idx));
            blocks.push(
                <h4 key={`h4-${idx}`} className="pt-1 font-semibold text-foreground">
                    {renderInlineMarkdown(line.slice(4))}
                </h4>,
            );
        } else if (line.startsWith('## ')) {
            flushList(String(idx));
            blocks.push(
                <h3 key={`h3-${idx}`} className="pt-1 text-sm font-semibold text-foreground">
                    {renderInlineMarkdown(line.slice(3))}
                </h3>,
            );
        } else if (line.startsWith('- ') || line.startsWith('* ')) {
            listItems.push(<li key={`li-${idx}`}>{renderInlineMarkdown(line.slice(2))}</li>);
        } else {
            flushList(String(idx));
            blocks.push(<p key={`p-${idx}`}>{renderInlineMarkdown(line)}</p>);
        }
    });
    flushList('end');

    return (
        <div className="mt-2 max-h-64 space-y-2 overflow-auto rounded-md border bg-muted/40 p-3 text-xs leading-relaxed text-muted-foreground">
            {blocks}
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
                if (
                    res.data?.current_version === targetVersion ||
                    res.status === 200
                ) {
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
            }>(applySystemUpdate.url());
            toast.success(
                `Updated to ${res.data.to_version}. Restarting application...`,
            );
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
                        {status && !status.enabled && (
                            <Badge variant="outline" className="text-xs font-normal text-muted-foreground">
                                Disabled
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

                    {status?.update_available && status?.can_self_update && (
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
                                    <AlertDialogDescription>
                                        This will download{' '}
                                        <span className="font-mono">{status.asset_name}</span>
                                        {status.asset_size
                                            ? ` (${formatBytes(status.asset_size)})`
                                            : ''}
                                        , verify its SHA-256 checksum, run database migrations,
                                        replace the running binary, and restart the application.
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
                    )}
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

                        {status.unsupported_reason && (
                            <div className="rounded-md border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
                                {status.unsupported_reason}
                            </div>
                        )}

                        {status.release_notes && (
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
                                        {notesOpen ? 'Hide release notes' : 'Show release notes'}
                                    </Button>
                                </CollapsibleTrigger>
                                <CollapsibleContent>
                                    <ReleaseNotes notes={status.release_notes} />
                                </CollapsibleContent>
                            </Collapsible>
                        )}
                    </>
                ) : null}
            </CardContent>
        </Card>
    );
}
