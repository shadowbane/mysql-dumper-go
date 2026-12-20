import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type SystemInfo } from '@/types/dashboard';
import { router } from '@inertiajs/react';
import { MessageCircle, RefreshCcw, RefreshCw, Trash2 } from 'lucide-react';
import { useState } from 'react';

interface AdminControlPanelProps {
    systemInfo: SystemInfo;
}

type ActionType = 'clear-cache' | 'restart-horizon' | 'check-whatsapp' | 'relog-wa-device';

export function AdminControlPanel({ systemInfo }: AdminControlPanelProps) {
    const [loadingAction, setLoadingAction] = useState<ActionType | null>(null);

    const handleAction = (action: ActionType) => {
        setLoadingAction(action);

        router.post(
            `/widget/sysadmin/${action}`,
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setLoadingAction(null);
                },
            }
        );
    };

    const actions = [
        {
            key: 'clear-cache' as ActionType,
            label: 'Clear Cache',
            icon: Trash2,
            variant: 'default' as const,
        },
        {
            key: 'restart-horizon' as ActionType,
            label: 'Restart Horizon',
            icon: RefreshCw,
            variant: 'secondary' as const,
        },
        {
            key: 'check-whatsapp' as ActionType,
            label: 'Check Whatsapp',
            icon: MessageCircle,
            variant: 'outline' as const,
        },
        {
            key: 'relog-wa-device' as ActionType,
            label: 'Relog WA',
            icon: RefreshCcw,
            variant: 'outline' as const,
        },
    ];

    return (
        <Card>
            <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-4">
                <CardTitle className="text-sm font-bold uppercase tracking-wide text-muted-foreground">
                    Admin Control Panel
                </CardTitle>
                <span className="text-sm text-muted-foreground">
                    Laravel v{systemInfo.laravelVersion} (PHP v{systemInfo.phpVersion})
                </span>
            </CardHeader>
            <CardContent>
                <div className="flex flex-wrap gap-3">
                    {actions.map((action) => (
                        <Button
                            key={action.key}
                            variant={action.variant}
                            onClick={() => handleAction(action.key)}
                            disabled={loadingAction !== null}
                        >
                            <action.icon
                                className={loadingAction === action.key ? 'animate-spin' : ''}
                            />
                            {loadingAction === action.key ? 'Processing...' : action.label}
                        </Button>
                    ))}
                </div>
            </CardContent>
        </Card>
    );
}
