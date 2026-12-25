import { beforeAll, describe, expect, it } from 'vitest';

import i18n from '@/i18n';
import zhText from '@/locales/zh-CN.text.json';

import {
  MENU_GROUPS,
  defaultGroupKeyOf,
  isMenuGroupKey,
  menuGroupKeys,
  menuGroupLabel,
} from './menuGroups';

beforeAll(async () => {
  await i18n.changeLanguage('zh-CN');
});

describe('menuGroups', () => {
  it('保持 5 个分组 key 及其原有中文文案', () => {
    expect(menuGroupKeys()).toEqual(['work', 'recruit', 'collab', 'resources', 'org']);
    expect(menuGroupKeys().map((key) => menuGroupLabel(key))).toEqual([
      '我的工作',
      '成员与招新',
      '协作与活动',
      '资源与财务',
      '组织与系统',
    ]);
  });

  it('分组文案来自既有 text 词条（不新增硬编码 UI 字符串）', () => {
    for (const key of menuGroupKeys()) {
      expect(Object.values(zhText)).toContain(menuGroupLabel(key));
    }
  });

  it('isMenuGroupKey 只接受合法枚举', () => {
    expect(isMenuGroupKey('work')).toBe(true);
    expect(isMenuGroupKey('collab')).toBe(true);
    expect(isMenuGroupKey('unknown')).toBe(false);
    expect(isMenuGroupKey('')).toBe(false);
    expect(isMenuGroupKey(undefined)).toBe(false);
    expect(isMenuGroupKey(null)).toBe(false);
    expect(isMenuGroupKey(123)).toBe(false);
    expect(isMenuGroupKey(['work'])).toBe(false);
  });

  it('defaultGroupKeyOf 给出默认归属，未分组菜单返回 undefined', () => {
    expect(defaultGroupKeyOf('/dashboard')).toBe('work');
    expect(defaultGroupKeyOf('/notification')).toBe('work');
    expect(defaultGroupKeyOf('/member')).toBe('recruit');
    expect(defaultGroupKeyOf('/task')).toBe('collab');
    expect(defaultGroupKeyOf('/contract')).toBe('resources');
    expect(defaultGroupKeyOf('/system')).toBe('org');
    // 现网中不属于任何分组的菜单
    expect(defaultGroupKeyOf('/activity')).toBeUndefined();
    expect(defaultGroupKeyOf('/schedule')).toBeUndefined();
    // 非菜单路由
    expect(defaultGroupKeyOf('/charter')).toBeUndefined();
    expect(defaultGroupKeyOf('/user/profile')).toBeUndefined();
  });

  it('每个 path 只归属一个分组，共覆盖 22 项（activity/schedule 除外）', () => {
    const all = MENU_GROUPS.flatMap((group) => group.paths);
    expect(all).toHaveLength(22);
    expect(new Set(all).size).toBe(all.length);
  });
});
