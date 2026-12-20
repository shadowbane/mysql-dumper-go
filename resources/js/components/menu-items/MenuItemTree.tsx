import {
    type MenuItem,
    type MenuItemTreeData,
    type ReorderItem,
} from '@/types/menu-item';
import { SortableTree, type TreeItems } from 'dnd-kit-sortable-tree';
import { MenuItemTreeItem } from './MenuItemTreeItem';

interface MenuItemTreeProps {
    items: TreeItems<MenuItemTreeData>;
    onChange: (items: TreeItems<MenuItemTreeData>) => void;
    maxDepth?: number;
}

export function MenuItemTree({
    items,
    onChange,
}: MenuItemTreeProps) {
    return (
        <div className="space-y-1">
            <SortableTree
                items={items}
                onItemsChanged={onChange}
                TreeItemComponent={MenuItemTreeItem}
                indentationWidth={24}
                pointerSensorOptions={{
                    activationConstraint: {
                        distance: 5,
                    },
                }}
            />
        </div>
    );
}

// Convert flat MenuItem array from backend to tree structure for dnd-kit
export function buildTreeFromMenuItems(
    items: MenuItem[],
): TreeItems<MenuItemTreeData> {
    const itemMap = new Map<number, MenuItem>();
    items.forEach((item) => itemMap.set(item.id as number, item));

    const buildChildren = (
        parentId: number | null,
    ): TreeItems<MenuItemTreeData> => {
        return items
            .filter((item) => item.parent_id === parentId)
            .sort((a, b) => (a.lft || 0) - (b.lft || 0))
            .map((item) => ({
                id: String(item.id),
                name: item.name,
                icon: item.icon,
                children: buildChildren(item.id as number),
            }));
    };

    return buildChildren(null);
}

// Convert tree structure back to flat array with nested set values for backend
export function calculateNestedSetValues(
    items: TreeItems<MenuItemTreeData>,
): ReorderItem[] {
    const result: ReorderItem[] = [];
    let counter = 1;

    const processNode = (
        node: TreeItems<MenuItemTreeData>[number],
        parentId: number | null,
        depth: number,
    ): void => {
        const left = counter++;

        // Process children first to calculate right value correctly
        if (node.children && node.children.length > 0) {
            node.children.forEach((child) => {
                processNode(child, Number(node.id), depth + 1);
            });
        }

        const right = counter++;

        result.push({
            item_id: Number(node.id),
            parent_id: parentId,
            depth,
            left,
            right,
        });
    };

    items.forEach((item) => {
        processNode(item, null, 0);
    });

    return result;
}
