import { useLocale, tx } from '@/i18n/text';
import React, { useEffect, useMemo, useState } from 'react';
import type { MenuProps } from 'antd';
import { useLocation } from 'react-router-dom';
import { useSelector } from 'react-redux';
import {
  DashboardOutlined,
  UserOutlined,
  TeamOutlined,
  ScheduleOutlined,
  CalendarOutlined,
  CarryOutOutlined,
  CheckCircleOutlined,
  ApartmentOutlined,
  ReadOutlined,
  BarChartOutlined,
  SettingOutlined,
  BellOutlined,
  FolderOutlined,
  BookOutlined,
  FormOutlined,
  DollarOutlined,
  AlertOutlined,
  FileProtectOutlined,
  NotificationOutlined,
  FieldTimeOutlined,
  MonitorOutlined,
  CloudServerOutlined,
} from '@ant-design/icons';

import routes, { AppRouteObject, RouteMeta } from '@/router/routes';
import { applyMenuPreferences } from '@/hooks/menuMerge';
import { menuGroupLabel } from '@/router/menuGroups';
import { selectCollapsed } from '@/store/slices/appSlice';
import { isRegisteredOnly, registeredPageAllowed } from '@/utils/registeredUser';
import { selectCurrentUser, selectPermissions, selectRoles } from '@/store/slices/userSlice';
import { selectPreferencesForOwner, selectTemplateForOwner } from '@/store/slices/menuDataSlice';
import { useFeatureFlags } from '@/hooks/useFeature';
import { useTranslation } from 'react-i18next';

export type MenuItem = NonNullable<MenuProps['items']>[number];

export interface UseMenuResult {
  menuItems: MenuItem[];
  selectedKeys: string[];
  openKeys: string[];
  setOpenKeys: (keys: string[]) => void;
  collapsed: boolean;
  searchKeyword: string;
  setSearchKeyword: (keyword: string) => void;
}

interface MenuNode {
  key: string;
  icon?: React.ReactNode;
  label: string;
  children?: MenuNode[];
}

/** 顶层菜单节点类型（供菜单设置等页面复用同一份菜单数据）。 */
export type { MenuNode };

const iconMap: Record<string, React.FC> = {
  DashboardOutlined,
  UserOutlined,
  TeamOutlined,
  ScheduleOutlined,
  CalendarOutlined,
  CarryOutOutlined,
  CheckCircleOutlined,
  ApartmentOutlined,
  ReadOutlined,
  BarChartOutlined,
  SettingOutlined,
  BellOutlined,
  FolderOutlined,
  BookOutlined,
  FormOutlined,
  DollarOutlined,
  AlertOutlined,
  FileProtectOutlined,
  NotificationOutlined,
  FieldTimeOutlined,
  MonitorOutlined,
  CloudServerOutlined,
};

function hasMenuPermission(
  permissions: string[],
  meta?: RouteMeta,
  flags?: Record<string, boolean>,
): boolean {
  if (meta?.featureFlag && !flags?.[meta.featureFlag]) return false;
  if (permissions.includes('*')) return true;
  if (!meta?.permission) return true;
  return permissions.includes(meta.permission);
}

function hasVisibleChildren(
  route: AppRouteObject,
  permissions: string[],
  flags?: Record<string, boolean>,
): boolean {
  if (route.meta?.featureFlag && !flags?.[route.meta.featureFlag]) return false;
  if (!route.children || route.children.length === 0) return false;
  return route.children.some((child) => {
    if (child.meta?.hidden) return false;
    if (child.children && child.children.length > 0) {
      return hasVisibleChildren(child, permissions, flags);
    }
    return hasMenuPermission(permissions, child.meta, flags);
  });
}

function buildMenuNodes(
  routeList: AppRouteObject[],
  permissions: string[],
  parentPath: string,
  labelOf: (path: string, fallback: string) => string,
  flags?: Record<string, boolean>,
): MenuNode[] {
  return routeList
    .filter((route) => !route.meta?.hidden && route.path && route.path !== '*')
    .filter((route) => {
      if (route.children && route.children.length > 0) {
        return hasVisibleChildren(route, permissions, flags);
      }
      return hasMenuPermission(permissions, route.meta, flags);
    })
    .map((route) => {
      const fullPath = route.path!.startsWith('/') ? route.path! : `${parentPath}/${route.path}`;
      const IconComponent = route.meta?.icon ? iconMap[route.meta.icon] : null;
      const node: MenuNode = {
        key: fullPath,
        icon: IconComponent ? <IconComponent /> : undefined,
        label: labelOf(fullPath, route.meta?.title || route.path || ''),
      };
      if (route.children && route.children.length > 0) {
        const childItems = buildMenuNodes(
          route.children.filter((c) => c.path !== 'index'),
          permissions,
          fullPath,
          labelOf,
          flags,
        );
        if (childItems.length > 0) {
          node.children = childItems;
        }
      }
      return node;
    });
}

function filterMenuNodes(nodes: MenuNode[], keyword: string): MenuNode[] {
  const kw = keyword.trim().toLowerCase();
  if (!kw) return nodes;
  const result: MenuNode[] = [];
  for (const node of nodes) {
    const selfMatch = node.label.toLowerCase().includes(kw);
    const children = node.children ? filterMenuNodes(node.children, keyword) : [];
    if (selfMatch) {
      result.push(node);
    } else if (children.length > 0) {
      result.push({ ...node, children });
    }
  }
  return result;
}

function collectOpenKeys(nodes: MenuNode[]): string[] {
  const keys: string[] = [];
  for (const node of nodes) {
    if (node.children && node.children.length > 0) {
      keys.push(node.key, ...collectOpenKeys(node.children));
    }
  }
  return keys;
}

function toAntdItems(nodes: MenuNode[]): MenuItem[] {
  return nodes.map((node) => ({
    key: node.key,
    icon: node.icon,
    label: node.label,
    children: node.children ? toAntdItems(node.children) : undefined,
  })) as MenuItem[];
}

/**
 * 第一层菜单数据：权限 / featureFlag / meta.hidden 过滤后的顶层菜单节点。
 *
 * 尚未应用工作空间模板与个人偏好，顺序为 routes.tsx 的静态声明顺序。
 * 菜单渲染（useMenu）与菜单设置页共用这一个入口，保证候选菜单来自同一菜单引擎。
 */
export function useMenuBaseNodes(): MenuNode[] {
  const uiLanguage = useLocale();
  const permissions = useSelector(selectPermissions);
  const { flags } = useFeatureFlags();
  const { t } = useTranslation();

  return useMemo(() => {
    // Invalidate cached labels when the selected language changes.
    void uiLanguage;
    const layoutRoute = (routes as AppRouteObject[]).find((r) =>
      r.children?.some((child) => child.path === 'dashboard'),
    );
    const labelOf = (path: string, fallback: string) =>
      t(`menu.${path}`, { defaultValue: fallback });
    return layoutRoute?.children
      ? buildMenuNodes(layoutRoute.children, permissions, '', labelOf, flags)
      : [];
  }, [permissions, flags, t, uiLanguage]);
}

/**
 * 侧栏菜单：按权限过滤、关键词搜索、折叠与 selected/open keys。
 */
export function useMenu(): UseMenuResult {
  const uiLanguage = useLocale();
  const location = useLocation();
  const collapsed = useSelector(selectCollapsed);
  const roles = useSelector(selectRoles);
  const registeredOnly = isRegisteredOnly(roles);
  const ownerKey = useSelector(selectCurrentUser)?.id ?? null;
  // 仅当模板属于当前用户且状态为 ready 时返回，否则为 null（回退静态菜单）
  const template = useSelector(selectTemplateForOwner(ownerKey));
  // 个人偏好与模板同源；无偏好 / 加载失败时为 []，即全部沿用模板默认
  const preferences = useSelector(selectPreferencesForOwner(ownerKey));
  const [searchKeyword, setSearchKeyword] = useState('');
  const [openKeys, setOpenKeys] = useState<string[]>([]);

  const candidateNodes = useMenuBaseNodes();

  // 第一层：权限 / featureFlag / meta.hidden / 注册用户限制（模板永远无法绕过）
  const baseNodes = useMemo(() => {
    // Invalidate cached labels when the selected language changes.
    void uiLanguage;
    if (!registeredOnly) return candidateNodes;
    const filter = (items: MenuNode[]): MenuNode[] =>
      items.flatMap((node) => {
        const children = node.children ? filter(node.children) : undefined;
        return children?.length || registeredPageAllowed(node.key) ? [{ ...node, children }] : [];
      });
    return filter(candidateNodes);
  }, [candidateNodes, registeredOnly, uiLanguage]);

  // 第二层：模板合并 + 个人偏好（显隐 / 排序 / 分组）；无模板且无偏好时原样返回
  const merged = useMemo(() => {
    void uiLanguage;
    const result = applyMenuPreferences(baseNodes, template?.menu_config ?? null, preferences);
    if (!registeredOnly) return result;
    // /charter 不参与模板排序，仍由注册用户逻辑固定追加在末尾
    const charter: MenuNode = { key: '/charter', label: tx('协会章程'), icon: <ReadOutlined /> };
    return { ...result, nodes: [...result.nodes, charter] };
  }, [baseNodes, template, preferences, registeredOnly, uiLanguage]);

  const visibleNodes = useMemo(() => {
    void uiLanguage;
    return filterMenuNodes(merged.nodes, searchKeyword);
  }, [merged, searchKeyword, uiLanguage]);

  const menuItems = useMemo(() => {
    // Invalidate cached labels when the selected language changes.
    void uiLanguage;
    const visibleKeys = new Set(visibleNodes.map((node) => node.key));

    // 分组：顺序与成员均来自合并结果；搜索后为空的组不渲染
    const groupItems = merged.groups.flatMap((bucket) => {
      const groupKey = bucket.key;
      if (!groupKey) return [];
      const children = bucket.nodes.filter((node) => visibleKeys.has(node.key));
      if (children.length === 0) return [];
      return [
        {
          type: 'group' as const,
          key: `menu-group-${groupKey}`,
          label: menuGroupLabel(groupKey),
          children: toAntdItems(children),
        },
      ];
    });

    // 未归入任何分组的节点（如 /charter、无模板时的 /activity、/schedule）追加在末尾
    const grouped = new Set(
      merged.groups
        .filter((bucket) => bucket.key !== null)
        .flatMap((bucket) => bucket.nodes.map((node) => node.key)),
    );
    const tail = visibleNodes.filter((node) => !grouped.has(node.key));

    return [...groupItems, ...toAntdItems(tail)];
  }, [merged, visibleNodes, uiLanguage]);
  const selectedKeys = useMemo(() => {
    void uiLanguage;
    return [location.pathname];
  }, [location.pathname, uiLanguage]);

  useEffect(() => {
    if (searchKeyword.trim()) {
      setOpenKeys(collectOpenKeys(visibleNodes));
      return;
    }
    const parts = location.pathname.split('/').filter(Boolean);
    setOpenKeys(parts.length < 2 ? [] : [`/${parts[0]}`]);
  }, [location.pathname, searchKeyword, visibleNodes]);

  return {
    menuItems,
    selectedKeys,
    openKeys,
    setOpenKeys,
    collapsed,
    searchKeyword,
    setSearchKeyword,
  };
}
