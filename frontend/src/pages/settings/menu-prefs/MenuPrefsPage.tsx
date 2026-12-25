import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Drawer,
  Empty,
  Modal,
  Space,
  Switch,
  Tag,
  Typography,
  message,
} from 'antd';
import { ArrowDownOutlined, ArrowUpOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';

import { apiErrorCode } from '@/api/error';
import {
  MENU_PREFERENCE_VERSION_CONFLICT,
  getMyMenuPreferences,
  resetMyMenuPreferences,
  saveMyMenuPreferences,
  type MenuPreference,
} from '@/api/menuPrefs';
import { useMenuBaseNodes } from '@/hooks/useMenu';
import { useMenuData } from '@/hooks/useMenuData';
import { usePermissions } from '@/hooks/usePermission';
import {
  buildMenuPrefsRows,
  hasMenuPrefsChanges,
  moveMenuPrefsRow,
  toPreferencePayload,
  type MenuPrefsRow,
} from './menuPrefsModel';

const PERMISSION_UPDATE = 'menu-prefs.preference.update';
const PERMISSION_RESET = 'menu-prefs.preference.reset';

/**
 * 菜单设置（menu-prefs 插件）。
 *
 * 页面只做「个人偏好」的读取、编辑与提交：
 * - 候选菜单来自统一菜单引擎（权限过滤后的顶层菜单 + 当前激活模板的 menu_config）；
 * - 显隐与排序保存后，refresh() 让 menuDataSlice 重新拉取，侧边栏立即重算；
 * - 版本冲突（36001）不覆盖服务端数据，重新拉取最新配置后由用户再确认。
 */
const MenuPrefsPage: React.FC = () => {
  const { t } = useTranslation();
  const [canUpdate, canReset] = usePermissions([PERMISSION_UPDATE, PERMISSION_RESET]);

  // 候选菜单：与侧边栏共用同一份「权限过滤后的顶层菜单」
  const nodes = useMenuBaseNodes();
  const { template, status: menuDataStatus, refresh: refreshMenuData } = useMenuData();

  const [preferences, setPreferences] = useState<MenuPreference[]>([]);
  const [version, setVersion] = useState(0);
  const [draft, setDraft] = useState<MenuPrefsRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const [conflict, setConflict] = useState(false);
  const [saved, setSaved] = useState<'saved' | 'reset' | null>(null);
  const [previewOpen, setPreviewOpen] = useState(false);

  // 服务端基线：模板 + 个人偏好渲染出的默认行，用于计算「未保存」与重置草稿
  const baseline = useMemo(
    () => buildMenuPrefsRows(nodes, template?.menu_config ?? null, preferences),
    [nodes, template, preferences],
  );

  useEffect(() => {
    setDraft(baseline);
  }, [baseline]);

  const dirty = useMemo(() => hasMenuPrefsChanges(draft, baseline), [draft, baseline]);

  /** 重新读取个人偏好（保存 / 冲突 / 恢复默认后都要以服务端为准）。 */
  const loadPreferences = useCallback(async (): Promise<boolean> => {
    setLoading(true);
    setLoadFailed(false);
    try {
      const data = await getMyMenuPreferences();
      setPreferences(data?.preferences ?? []);
      setVersion(data?.version ?? 0);
      return true;
    } catch {
      // 失败原因已由 request 拦截器统一提示
      setLoadFailed(true);
      return false;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadPreferences();
  }, [loadPreferences]);

  // 菜单缓存请求在飞时 force refresh 会被 thunk 的 loading 守卫丢弃，
  // 这里记一笔「落地后补刷」，保证保存后侧边栏一定拿到最新偏好。
  const refreshPending = useRef(false);
  const refreshMenu = useCallback(() => {
    if (menuDataStatus === 'loading') {
      refreshPending.current = true;
      return;
    }
    refreshPending.current = false;
    refreshMenuData();
  }, [menuDataStatus, refreshMenuData]);

  useEffect(() => {
    if (!refreshPending.current || menuDataStatus === 'loading') return;
    refreshPending.current = false;
    refreshMenuData();
  }, [menuDataStatus, refreshMenuData]);

  const nodeByKey = useMemo(() => new Map(nodes.map((node) => [node.key, node])), [nodes]);

  const toggleRow = (menuCode: string, enabled: boolean) => {
    setSaved(null);
    setSaveFailed(false);
    setDraft((current) =>
      current.map((row) => (row.menuCode === menuCode ? { ...row, enabled } : row)),
    );
  };

  const moveRow = (index: number, direction: 'up' | 'down') => {
    setSaved(null);
    setSaveFailed(false);
    setDraft((current) => moveMenuPrefsRow(current, index, direction));
  };

  const handleSave = async () => {
    if (!canUpdate || saving || !dirty) return;
    setSaving(true);
    setSaveFailed(false);
    setConflict(false);
    setSaved(null);
    const payload = toPreferencePayload(draft);
    if (payload.length === 0) {
      message.warning(t('menuPrefs.nothingConfigurable'));
      return;
    }
    try {
      await saveMyMenuPreferences({
        expected_version: version,
        preferences: payload,
      });
      setSaved('saved');
      // 重新加载偏好 → 基线同步为服务端最新结果（dirty 归零）
      await loadPreferences();
      refreshMenu();
    } catch (error) {
      if (apiErrorCode(error) === MENU_PREFERENCE_VERSION_CONFLICT) {
        // 版本冲突：不覆盖服务端，重新拉取最新配置由用户再次确认
        setConflict(true);
        await loadPreferences();
      } else {
        setSaveFailed(true);
      }
    } finally {
      setSaving(false);
    }
  };

  const runReset = async () => {
    setResetting(true);
    setSaveFailed(false);
    setConflict(false);
    setSaved(null);
    try {
      await resetMyMenuPreferences();
      setSaved('reset');
      await loadPreferences();
      refreshMenu();
    } catch {
      // 失败原因已由 request 拦截器统一提示
      setSaveFailed(true);
    } finally {
      setResetting(false);
    }
  };

  const confirmReset = () => {
    if (!canReset || resetting) return;
    Modal.confirm({
      title: t('menuPrefs.resetConfirmTitle'),
      content: t('menuPrefs.resetConfirmContent'),
      okText: t('menuPrefs.reset'),
      cancelText: t('common.cancel'),
      okButtonProps: { danger: true },
      onOk: () => runReset(),
    });
  };

  const busy = loading || menuDataStatus === 'loading' || saving || resetting;

  return (
    <Card
      title={t('menuPrefs.title')}
      extra={
        <Space>
          <Button onClick={() => setPreviewOpen(true)} disabled={draft.length === 0}>
            {t('menuPrefs.preview')}
          </Button>
          <Button danger onClick={confirmReset} disabled={!canReset} loading={resetting}>
            {t('menuPrefs.reset')}
          </Button>
          <Button
            type="primary"
            onClick={() => void handleSave()}
            disabled={!canUpdate || !dirty || busy || loadFailed}
            loading={saving}
          >
            {t('menuPrefs.save')}
          </Button>
        </Space>
      }
    >
      <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
        {t('menuPrefs.description')}
      </Typography.Paragraph>

      {loadFailed && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.loadFailed')}
          action={
            <Button size="small" onClick={() => void loadPreferences()}>
              {t('menuPrefs.retry')}
            </Button>
          }
        />
      )}

      {conflict && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.versionConflict')}
        />
      )}

      {saveFailed && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.saveFailed')}
        />
      )}

      {saved === 'saved' && (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.saveSuccess')}
        />
      )}

      {saved === 'reset' && (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.resetSuccess')}
        />
      )}

      {dirty && !saving && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('menuPrefs.unsaved')}
        />
      )}

      {loading || menuDataStatus === 'loading' ? (
        <div style={{ padding: 24, textAlign: 'center' }}>{t('menuPrefs.loading')}</div>
      ) : draft.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('menuPrefs.empty')} />
      ) : (
        <div>
          {draft.map((row, index) => {
            const node = nodeByKey.get(row.menuCode);
            const name = node?.label ?? row.menuCode;
            return (
              <div
                key={row.menuCode}
                data-testid="menu-prefs-row"
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 12,
                  padding: '10px 0',
                  borderBottom: '1px solid rgba(5, 5, 5, 0.06)',
                }}
              >
                <span style={{ width: 32, textAlign: 'center', opacity: 0.65 }}>{index + 1}</span>
                <span style={{ width: 20, textAlign: 'center' }}>{node?.icon}</span>
                <span style={{ flex: 1, minWidth: 120 }}>{name}</span>
                {!row.templateVisible && (
                  <Tag color="warning" data-testid="template-hidden-tag">
                    {t('menuPrefs.templateHidden')}
                  </Tag>
                )}
                {!row.inTemplate && (
                  <Tag data-testid="not-in-template-tag">{t('menuPrefs.notInTemplate')}</Tag>
                )}
                <Switch
                  checked={row.enabled}
                  aria-label={t('menuPrefs.toggleVisible', { name })}
                  disabled={!canUpdate || !row.inTemplate}
                  onChange={(checked) => toggleRow(row.menuCode, checked)}
                />
                <Button
                  size="small"
                  type="text"
                  icon={<ArrowUpOutlined />}
                  aria-label={t('menuPrefs.moveUp')}
                  disabled={!canUpdate || !row.inTemplate || index === 0}
                  onClick={() => moveRow(index, 'up')}
                />
                <Button
                  size="small"
                  type="text"
                  icon={<ArrowDownOutlined />}
                  aria-label={t('menuPrefs.moveDown')}
                  disabled={!canUpdate || !row.inTemplate || index === draft.length - 1}
                  onClick={() => moveRow(index, 'down')}
                />
              </div>
            );
          })}
        </div>
      )}

      <Drawer
        open={previewOpen}
        title={t('menuPrefs.previewTitle')}
        width={360}
        onClose={() => setPreviewOpen(false)}
        destroyOnClose
      >
        <Typography.Paragraph type="secondary">{t('menuPrefs.previewHint')}</Typography.Paragraph>
        <div data-testid="menu-prefs-preview">
          {draft.map((row, index) => {
            const node = nodeByKey.get(row.menuCode);
            return (
              <div
                key={row.menuCode}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 8,
                  padding: '6px 0',
                  opacity: row.enabled ? 1 : 0.4,
                }}
              >
                <span style={{ width: 24, textAlign: 'center' }}>{index + 1}</span>
                <span style={{ width: 20, textAlign: 'center' }}>{node?.icon}</span>
                <span style={{ flex: 1 }}>{node?.label ?? row.menuCode}</span>
                {!row.enabled && <Tag>{t('menuPrefs.hiddenTag')}</Tag>}
              </div>
            );
          })}
        </div>
      </Drawer>
    </Card>
  );
};

export default MenuPrefsPage;
