import { DynamicIcon } from '@/components/dynamic-icon';
import { cn } from '@/lib/utils';
import { type MenuItemTreeData } from '@/types/menu-item';
import { type UniqueIdentifier } from '@dnd-kit/core';
import {
    SimpleTreeItemWrapper,
    type TreeItemComponentProps,
} from 'dnd-kit-sortable-tree';
import * as React from 'react';

type MinimalTreeItem = TreeItemComponentProps<MenuItemTreeData> & {
    item: {
        id: UniqueIdentifier;
        name: string;
        icon: string | null;
        children?: MinimalTreeItem['item'][];
    };
};

export const MenuItemTreeItem = React.forwardRef<
    HTMLDivElement,
    MinimalTreeItem
>((props, ref) => {
    return (
        <SimpleTreeItemWrapper {...props} ref={ref}>
            <div
                className={cn(
                    'flex flex-1 items-center gap-3 rounded-md bg-card px-3 py-2.5',
                    'transition-colors hover:bg-accent/50',
                )}
            >
                {props.item.icon && (
                    <DynamicIcon
                        name={props.item.icon}
                        className="h-4 w-4 text-muted-foreground"
                    />
                )}

                <span className="flex-1 text-sm font-medium">
                    {props.item.name}
                </span>
            </div>
        </SimpleTreeItemWrapper>
    );
});

MenuItemTreeItem.displayName = 'MenuItemTreeItem';
