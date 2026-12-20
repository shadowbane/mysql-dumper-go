import HeadingSmall from '@/components/heading-small';
import {
    MenuItemTree,
    buildTreeFromMenuItems,
    calculateNestedSetValues,
} from '@/components/menu-items/MenuItemTree';
import { Alert, AlertDescription } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import { useFlashMessages } from '@/hooks/use-flash-messages';
import { useTranslations } from '@/hooks/use-translations';
import AppLayout from '@/layouts/app-layout';
import { index as menuItemsIndex, saveReorder } from '@/routes/menu-item';
import { type BreadcrumbItem, SharedData } from '@/types';
import { type MenuItem, type MenuItemTreeData } from '@/types/menu-item';
import { Permissions } from '@/types/page-permission';
import { Head, router, usePage } from '@inertiajs/react';
import { type TreeItems } from 'dnd-kit-sortable-tree';
import { ArrowLeft, RotateCcw, Save, XCircle } from 'lucide-react';
import { useMemo, useState } from 'react';

interface Props extends SharedData {
    menuItems: MenuItem[];
    permissions: Permissions;
}

export default function MenuItemReorder({ menuItems }: Props) {
    useFlashMessages();
    const { t } = useTranslations();

    const { errors } = usePage().props as {
        errors: Record<string, string | string[]>;
    };
    const breadcrumbs: BreadcrumbItem[] = [
        { title: t('admin'), href: '/admin' },
        { title: t('admin.menu_items'), href: menuItemsIndex.url() },
        { title: t('admin.reorder'), href: '#' },
    ];

    // Local errors from callbacks (not from props)
    const [localErrors, setLocalErrors] = useState<string[]>([]);

    const initialTreeItems = useMemo(
        () => buildTreeFromMenuItems(menuItems),
        [menuItems],
    );

    const [items, setItems] =
        useState<TreeItems<MenuItemTreeData>>(initialTreeItems);
    const [isDirty, setIsDirty] = useState(false);
    const [isSubmitting, setIsSubmitting] = useState(false);

    // Derive errors from props (no useState needed for this)
    const propsErrors = useMemo(() => {
        if (isSubmitting || !errors || Object.keys(errors).length === 0) {
            return [];
        }
        const formErrors: string[] = [];
        for (const [, value] of Object.entries(errors)) {
            const errorMessage = Array.isArray(value) ? value[0] : value;
            formErrors.push(errorMessage || '');
        }
        return formErrors;
    }, [errors, isSubmitting]);

    // Combine props errors and local errors
    const generalErrors = useMemo(
        () => [...propsErrors, ...localErrors],
        [propsErrors, localErrors],
    );

    const handleTreeChange = (newItems: TreeItems<MenuItemTreeData>) => {
        setItems(newItems);
        setIsDirty(true);
    };

    const handleReset = () => {
        setItems(initialTreeItems);
        setIsDirty(false);
        setLocalErrors([]);
    };

    const handleSave = () => {
        setIsSubmitting(true);
        setLocalErrors([]);

        const reorderData = calculateNestedSetValues(items);

        router.post(
            saveReorder.url(),
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            { tree: reorderData } as any,
            {
                onSuccess: () => {
                    setIsDirty(false);

                    setTimeout(() => {
                        window.location.reload();
                    }, 1000);
                },
                onError: (serverErrors) => {
                    console.error('Server errors:', serverErrors);
                },
                onFinish: () => {
                    setIsSubmitting(false);
                },
            },
        );
    };

    return (
        <AppLayout breadcrumbs={breadcrumbs}>
            <Head title={t('admin.reorder_menu_items')} />

            <div className="flex h-full flex-1 flex-col gap-4 rounded-xl p-4">
                <div className="space-y-6">
                    <div className="flex items-center justify-between">
                        <HeadingSmall
                            title={t('admin.reorder_menu_items')}
                            description="Drag and drop to reorder menu items. Changes are not saved until you click Save."
                        />
                        <Button
                            variant="outline"
                            onClick={() => router.visit(menuItemsIndex.url())}
                        >
                            <ArrowLeft className="mr-2 h-4 w-4" />
                            Back to List
                        </Button>
                    </div>

                    {/* General Errors */}
                    {generalErrors.length > 0 && (
                        <div className="space-y-2">
                            {generalErrors.map((error, index) => (
                                <Alert key={index} variant="destructive">
                                    <XCircle className="h-4 w-4" />
                                    <AlertDescription>{error}</AlertDescription>
                                </Alert>
                            ))}
                        </div>
                    )}

                    <Card>
                        <CardHeader>
                            <CardTitle>Menu Structure</CardTitle>
                            <CardDescription>
                                Drag items to reorder. Nest items by dragging
                                them under a parent. Maximum nesting depth: 3
                                levels.
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            {items.length === 0 ? (
                                <div className="py-8 text-center text-muted-foreground">
                                    No menu items found.
                                </div>
                            ) : (
                                <MenuItemTree
                                    items={items}
                                    onChange={handleTreeChange}
                                    maxDepth={3}
                                />
                            )}
                        </CardContent>
                    </Card>

                    <div className="flex gap-2">
                        <Button
                            onClick={handleSave}
                            disabled={!isDirty || isSubmitting}
                        >
                            <Save className="mr-2 h-4 w-4" />
                            {isSubmitting ? 'Saving...' : 'Save Order'}
                        </Button>
                        <Button
                            variant="outline"
                            onClick={handleReset}
                            disabled={!isDirty || isSubmitting}
                        >
                            <RotateCcw className="mr-2 h-4 w-4" />
                            Reset
                        </Button>
                    </div>
                </div>
            </div>
        </AppLayout>
    );
}
