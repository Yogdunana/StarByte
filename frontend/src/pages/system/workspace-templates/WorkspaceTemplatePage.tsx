import { tx } from '@/i18n/text';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Divider,
  Empty,
  Form,
  Input,
  Modal,
  Select,
  Skeleton,
  Space,
  Switch,
  Table,
  Tag,
  message,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { ArrowDownOutlined, ArrowUpOutlined, PlusOutlined } from '@ant-design/icons';
import { useTranslation } from 'react-i18next';
import {
  activateWorkspaceTemplate,
  createWorkspaceTemplate,
  deleteWorkspaceTemplate,
  getWorkspaceTemplate,
  listWorkspaceTemplates,
  updateWorkspaceTemplate,
  type WorkspaceTemplate,
} from '@/api/workspace';
import { formatMinute } from '@/utils/datetime';
import { usePermissions } from '@/hooks/usePermission';
import { useMenuData } from '@/hooks/useMenuData';
import { isMenuGroupKey, menuGroupLabel, type MenuConfigItem } from '@/router/menuGroups';
import {
  CODE_PATTERN,
  GROUP_KEY_PATTERN,
  MAX_MENU_CONFIG_ITEMS,
  MENU_PATH_WHITELIST,
  TEMPLATE_MENU_GROUP_KEYS,
  buildMenuPreview,
  canMove,
  emptyFormValues,
  fromTemplate,
  moveRows,
  runeLength,
  toCreateInput,
  toUpdateInput,
  type MenuConfigRow,
  type MoveDirection,
  type TemplateFormValues,
} from './menuEditorModel';

/** 每页条数：后端 page_size 上限 100，默认 10。 */
const PAGE_SIZE = 10;

/**
 * 工作空间模板列表（阶段 3.3.1 ~ 3.3.4）。
 *
 * 3.3.2 新增：新建（workspace:create）/ 编辑（workspace:update）弹窗与基础 menu_config 编辑。
 * 3.3.3 增量：菜单项上移 / 下移、隐藏项标识与计数、基于表单数据的实时菜单预览。
 * 3.3.4 收尾：激活（workspace:apply）与删除（workspace:delete），含二次确认与菜单缓存刷新。
 */
const WorkspaceTemplatePage: React.FC = () => {
  const { t } = useTranslation();
  const [canCreate, canUpdate, canApply, canDelete] = usePermissions([
    'workspace:create',
    'workspace:update',
    'workspace:apply',
    'workspace:delete',
  ]);

  const [rows, setRows] = useState<WorkspaceTemplate[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  // 只记录「是否失败」，错误文案渲染时翻译，切换语言可即时更新
  const [failed, setFailed] = useState(false);

  // 行级操作进行中的模板 ID（同时用于防重复提交）
  const [activatingId, setActivatingId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  // 表单状态
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<WorkspaceTemplate | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [form] = Form.useForm<TemplateFormValues>();

  // 只读详情（PRD §9.1）：只要有 workspace:read（页面路由已守卫）即可查看，
  // 不依赖 create/update/apply/delete，视图内不提供任何写入口。
  const [detailOpen, setDetailOpen] = useState(false);
  const [viewing, setViewing] = useState<WorkspaceTemplate | null>(null);

  // 订阅表单中的 menu_config，供预览、隐藏标识与顺序按钮实时使用（只读，不回写表单）。
  const menuRows = Form.useWatch('menu_config', form) as MenuConfigRow[] | undefined;
  const preview = useMemo(() => buildMenuPreview(menuRows), [menuRows]);

  const { refresh: refreshMenuData, status: menuDataStatus } = useMenuData();
  // 菜单缓存请求在飞时 force refresh 会被 thunk 的 loading 守卫丢弃，
  // 这里记一笔「落地后补刷」，保证激活/编辑/删除后菜单一定拿到最新模板。
  const refreshPending = useRef(false);

  const refreshMenuCache = useCallback(() => {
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

  const load = useCallback(async () => {
    setLoading(true);
    setFailed(false);
    try {
      const result = await listWorkspaceTemplates({ page, page_size: PAGE_SIZE });
      setRows(result.list);
      setTotal(result.total);
    } catch {
      // 失败原因已由 request 拦截器统一提示，这里只切换到页面错误态
      setRows([]);
      setTotal(0);
      setFailed(true);
    } finally {
      setLoading(false);
    }
  }, [page]);

  useEffect(() => {
    void load();
  }, [load]);

  /** 模式：editing 非空为编辑，否则为新建（显式派生，避免状态串扰）。 */
  const mode = editing ? 'edit' : 'create';

  const openCreate = () => {
    setEditing(null);
    form.resetFields();
    form.setFieldsValue(emptyFormValues());
    setOpen(true);
  };

  const openEdit = async (row: WorkspaceTemplate) => {
    setEditing(row);
    form.resetFields();
    setOpen(true);
    setDetailLoading(true);
    try {
      const detail = await getWorkspaceTemplate(row.id);
      form.setFieldsValue(fromTemplate(detail));
    } finally {
      setDetailLoading(false);
    }
  };

  const closeForm = () => {
    setOpen(false);
    setEditing(null);
    form.resetFields();
  };

  /**
   * 打开只读详情。
   *
   * 复用现有 GET /system/workspace-templates/:id（workspace:read），不新增后端接口。
   * 请求失败时关闭弹窗——详情页展示的是权威数据，拿不到数据就不应展示半成品。
   */
  const openDetail = async (row: WorkspaceTemplate) => {
    setViewing(null);
    setDetailOpen(true);
    setDetailLoading(true);
    try {
      setViewing(await getWorkspaceTemplate(row.id));
    } catch {
      // 失败原因已由 request 拦截器统一提示
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  const closeDetail = () => {
    setDetailOpen(false);
    setViewing(null);
  };

  /**
   * 上移 / 下移：与相邻项交换位置，直接写回 Form.List 的值数组。
   *
   * 由于提交走 form.validateFields()，顺序会按调整后的数组原样进入 menu_config，
   * 不存在「只改视觉顺序」的情况。
   */
  const moveMenuRow = (index: number, direction: MoveDirection) => {
    const current = (form.getFieldValue('menu_config') as MenuConfigRow[] | undefined) ?? [];
    form.setFieldValue('menu_config', moveRows(current, index, direction));
  };

  /**
   * 真正执行保存（新建 / 编辑）。
   *
   * target 由调用方传入而不是直接读 editing 状态：保存成功后 closeForm()
   * 会清空 editing，用入参可以稳定判断「改的是不是当前激活模板」。
   */
  const saveTemplate = async (values: TemplateFormValues, target: WorkspaceTemplate | null) => {
    setSubmitting(true);
    try {
      if (target) {
        await updateWorkspaceTemplate(target.id, toUpdateInput(values));
      } else {
        await createWorkspaceTemplate(toCreateInput(values));
      }
      message.success(t('workspace.saved'));
      closeForm();
      void load();
      // 编辑的是当前激活模板 → 菜单必须立刻用新的 menu_config 重算
      if (target?.is_active) refreshMenuCache();
    } catch {
      // 请求错误由 request 拦截器统一 message.error；
      // 此处不关闭弹窗、不重置表单，保留用户输入。
    } finally {
      setSubmitting(false);
    }
  };

  const handleSubmit = async () => {
    let values: TemplateFormValues;
    try {
      values = await form.validateFields();
    } catch {
      // 校验错误由 Form 就地展示，不提交
      return;
    }

    const target = editing;
    // PRD §3.4：编辑当前激活模板会影响全系统菜单，必须先二次确认。
    if (target?.is_active) {
      Modal.confirm({
        title: t('workspace.editActiveConfirmTitle'),
        content: t('workspace.editActiveConfirmContent', { name: target.name }),
        okText: t('workspace.save'),
        cancelText: t('common.cancel'),
        onOk: () => saveTemplate(values, target),
      });
      return;
    }
    await saveTemplate(values, target);
  };

  /**
   * 激活模板。
   *
   * 只发请求、不本地改 is_active：激活结果（含幂等激活）一律以服务端为准，
   * 成功后刷新列表与 active template，让 MainLayout 重新计算菜单。
   */
  const runActivate = async (row: WorkspaceTemplate) => {
    if (activatingId) return;
    setActivatingId(row.id);
    try {
      await activateWorkspaceTemplate(row.id);
      message.success(t('workspace.activateSuccess'));
      void load();
      refreshMenuCache();
    } catch {
      // 失败原因已由 request 拦截器统一提示；这里保留页面状态（不本地修改任何行）
    } finally {
      setActivatingId(null);
    }
  };

  const confirmActivate = (row: WorkspaceTemplate) => {
    Modal.confirm({
      title: t('workspace.activateConfirmTitle'),
      content: t('workspace.activateConfirmContent', { name: row.name }),
      okText: t('workspace.activate'),
      cancelText: t('common.cancel'),
      onOk: () => runActivate(row),
    });
  };

  /**
   * 删除模板。
   *
   * 系统预置与激活中模板由后端 Service 拒绝（35002），前端不自作判断、
   * 也不先从列表移除数据；只有请求成功才刷新列表。
   */
  const runDelete = async (row: WorkspaceTemplate) => {
    if (deletingId) return;
    setDeletingId(row.id);
    try {
      await deleteWorkspaceTemplate(row.id);
      message.success(t('workspace.deleteSuccess'));
      void load();
      // 极端竞态：列表里该行仍标记为激活但服务端已可删除，
      // 此时 active template 可能已变化，按服务端真实结果重新拉取。
      if (row.is_active) refreshMenuCache();
    } catch {
      // 后端拒绝（系统模板 / 激活模板）时保持列表原样，错误由拦截器提示
    } finally {
      setDeletingId(null);
    }
  };

  const confirmDelete = (row: WorkspaceTemplate) => {
    Modal.confirm({
      title: t('workspace.deleteConfirmTitle'),
      content: t('workspace.deleteConfirmContent', { name: row.name }),
      okText: t('common.delete'),
      cancelText: t('common.cancel'),
      okButtonProps: { danger: true },
      onOk: () => runDelete(row),
    });
  };

  // 表单校验规则（与后端 service 校验对齐）
  const codeRules = [
    { required: true, message: t('workspace.codeRequired') },
    { pattern: CODE_PATTERN, message: t('workspace.codeInvalid') },
  ];
  const nameRules = [
    { required: true, message: t('workspace.nameRequired') },
    {
      validator: (_: unknown, value: unknown) =>
        value == null || value === '' || runeLength(String(value)) <= 100
          ? Promise.resolve()
          : Promise.reject(new Error(t('workspace.nameTooLong'))),
    },
  ];
  const descriptionRules = [
    {
      validator: (_: unknown, value: unknown) =>
        value == null || runeLength(String(value)) <= 255
          ? Promise.resolve()
          : Promise.reject(new Error(t('workspace.descriptionTooLong'))),
    },
  ];
  const menuConfigRules = [
    {
      validator: (_: unknown, value: MenuConfigRow[] | undefined) => {
        if (!value || value.length === 0) return Promise.resolve();
        if (value.length > MAX_MENU_CONFIG_ITEMS) {
          return Promise.reject(new Error(t('workspace.menuTooMany')));
        }
        const seen = new Set<string>();
        for (const item of value) {
          if (!item.path) return Promise.reject(new Error(t('workspace.pathRequired')));
          if (seen.has(item.path)) return Promise.reject(new Error(t('workspace.pathDuplicate')));
          seen.add(item.path);
          if (item.group_key && !GROUP_KEY_PATTERN.test(item.group_key)) {
            return Promise.reject(new Error(t('workspace.groupKeyInvalid')));
          }
        }
        return Promise.resolve();
      },
    },
  ];

  // 菜单 path 选项（随当前语言渲染）
  const pathOptions = useMemo(
    () => MENU_PATH_WHITELIST.map((p) => ({ value: p, label: t(`menu.${p}`) })),
    [t],
  );

  // 分组选项：不分组 + 5 个系统分组
  const groupOptions = useMemo(
    () => [
      { value: '', label: t('workspace.noGroup') },
      ...TEMPLATE_MENU_GROUP_KEYS.map((k) => ({ value: k, label: menuGroupLabel(k) })),
    ],
    [t],
  );

  // 已被其它行占用的 path，在当前行的下拉中剔除（避免重复选择）
  const pathOptionsFor = (currentPath: string) => {
    const all = form.getFieldValue('menu_config') as MenuConfigRow[] | undefined;
    const used = new Set((all ?? []).filter((r) => r.path).map((r) => r.path));
    return pathOptions.filter((o) => o.value === currentPath || !used.has(o.value));
  };

  // 详情菜单行：数组顺序即模板顺序（从 1 编号），仅用于只读展示
  const detailMenuRows = useMemo(
    () => (viewing?.menu_config ?? []).map((item, index) => ({ ...item, order: index + 1 })),
    [viewing],
  );

  const detailColumns: ColumnsType<MenuConfigItem & { order: number }> = [
    { title: t('workspace.order'), dataIndex: 'order', width: 80 },
    {
      title: t('workspace.menuConfig'),
      render: (_, item) => t(`menu.${item.path}`),
    },
    {
      title: t('workspace.group'),
      width: 150,
      render: (_, item) =>
        isMenuGroupKey(item.group_key) ? menuGroupLabel(item.group_key) : t('workspace.noGroup'),
    },
    {
      title: t('workspace.status'),
      width: 100,
      render: (_, item) =>
        item.visible === false ? (
          <Tag color="warning">{t('workspace.visibleOff')}</Tag>
        ) : (
          <Tag color="green">{t('workspace.visibleOn')}</Tag>
        ),
    },
  ];

  const columns: ColumnsType<WorkspaceTemplate> = [
    { title: t('workspace.name'), dataIndex: 'name', width: 200 },
    { title: t('workspace.code'), dataIndex: 'code', width: 180 },
    {
      title: t('workspace.type'),
      width: 120,
      render: (_, row) => (
        <Tag color={row.is_system ? 'blue' : 'default'}>
          {row.is_system ? t('workspace.system') : t('workspace.custom')}
        </Tag>
      ),
    },
    {
      title: t('workspace.status'),
      width: 120,
      render: (_, row) => (
        <Tag color={row.is_active ? 'green' : 'default'}>
          {row.is_active ? t('workspace.active') : t('workspace.inactive')}
        </Tag>
      ),
    },
    {
      title: t('workspace.menuCount'),
      width: 120,
      render: (_, row) => row.menu_config?.length ?? 0,
    },
    {
      title: t('workspace.updatedAt'),
      width: 180,
      render: (_, row) => formatMinute(row.updated_at),
    },
    {
      title: t('workspace.actions'),
      width: 240,
      render: (_, row) => {
        const actions: React.ReactNode[] = [
          // 只读详情对 workspace:read 开放（页面路由已守卫），不受其它权限影响
          <Button key="view" type="link" onClick={() => void openDetail(row)}>
            {t('workspace.view')}
          </Button>,
        ];
        if (canUpdate) {
          actions.push(
            <Button key="edit" type="link" onClick={() => void openEdit(row)}>
              {t('workspace.edit')}
            </Button>,
          );
        }
        if (canApply) {
          actions.push(
            row.is_active ? (
              // 已激活模板不再提供可重复点击的激活入口
              <Button key="activate" type="link" aria-label={t('workspace.activate')} disabled>
                {t('workspace.activate')}
              </Button>
            ) : (
              <Button
                key="activate"
                type="link"
                aria-label={t('workspace.activate')}
                loading={activatingId === row.id}
                disabled={Boolean(activatingId) || Boolean(deletingId)}
                onClick={() => confirmActivate(row)}
              >
                {t('workspace.activate')}
              </Button>
            ),
          );
        }
        // PRD §9.2：系统预置模板与当前激活模板不提供删除入口（后端仍兜底拒绝）
        if (canDelete && !row.is_system && !row.is_active) {
          actions.push(
            <Button
              key="delete"
              type="link"
              danger
              aria-label={t('common.delete')}
              loading={deletingId === row.id}
              disabled={Boolean(activatingId) || Boolean(deletingId)}
              onClick={() => confirmDelete(row)}
            >
              {t('common.delete')}
            </Button>,
          );
        }
        return actions.length > 0 ? <Space size={0}>{actions}</Space> : '—';
      },
    },
  ];

  return (
    <Card
      title={t('workspace.title')}
      extra={
        canCreate ? (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
            {t('workspace.create')}
          </Button>
        ) : null
      }
    >
      {failed && (
        <Alert
          type="error"
          showIcon
          style={{ marginBottom: 16 }}
          message={t('workspace.loadFailed')}
          action={
            <Button size="small" onClick={() => void load()}>
              {t('workspace.retry')}
            </Button>
          }
        />
      )}
      <Table<WorkspaceTemplate>
        rowKey="id"
        dataSource={rows}
        columns={columns}
        loading={{ spinning: loading, tip: t('workspace.loading') }}
        scroll={{ x: 1100 }}
        locale={{ emptyText: failed ? t('workspace.loadFailed') : t('workspace.empty') }}
        pagination={{
          current: page,
          pageSize: PAGE_SIZE,
          total,
          showSizeChanger: false,
          onChange: (nextPage) => setPage(nextPage),
          showTotal: (count) => tx('共 {{value0}} 条', { value0: count }),
        }}
      />

      <Modal
        open={open}
        title={mode === 'edit' ? t('workspace.edit') : t('workspace.create')}
        onCancel={closeForm}
        onOk={() => void handleSubmit()}
        confirmLoading={submitting}
        maskClosable={false}
        destroyOnClose
        width={880}
        okText={t('workspace.save')}
        cancelText={t('common.cancel')}
      >
        <Form form={form} layout="vertical" disabled={detailLoading} preserve={false}>
          <Form.Item name="code" label={t('workspace.code')} rules={codeRules}>
            <Input
              disabled={mode === 'edit'}
              placeholder={t('workspace.codePlaceholder')}
              maxLength={50}
            />
          </Form.Item>
          <Form.Item name="name" label={t('workspace.name')} rules={nameRules}>
            <Input maxLength={100} />
          </Form.Item>
          <Form.Item name="description" label={t('workspace.description')} rules={descriptionRules}>
            <Input.TextArea rows={2} maxLength={255} showCount />
          </Form.Item>

          <Form.Item label={t('workspace.menuConfig')} extra={t('workspace.menuConfigHint')}>
            <Form.List name="menu_config" rules={menuConfigRules}>
              {(fields, { add, remove }) => (
                <div>
                  {fields.map((field) => {
                    const row = menuRows?.[field.name];
                    const currentPath = row?.path ?? '';
                    const hidden = row?.visible === false;
                    return (
                      <Space
                        key={field.key}
                        align="baseline"
                        style={{ display: 'flex', marginBottom: 8 }}
                      >
                        <Form.Item
                          name={[field.name, 'path']}
                          rules={[{ required: true, message: t('workspace.pathRequired') }]}
                          style={{ flex: '1 1 220px', marginBottom: 0 }}
                        >
                          <Select
                            showSearch
                            optionFilterProp="label"
                            placeholder={t('workspace.selectPath')}
                            options={pathOptionsFor(currentPath)}
                          />
                        </Form.Item>
                        <Form.Item
                          name={[field.name, 'group_key']}
                          style={{ width: 150, marginBottom: 0 }}
                        >
                          <Select options={groupOptions} />
                        </Form.Item>
                        <Form.Item
                          name={[field.name, 'visible']}
                          valuePropName="checked"
                          style={{ width: 80, marginBottom: 0 }}
                        >
                          <Switch
                            checkedChildren={t('workspace.visibleOn')}
                            unCheckedChildren={t('workspace.visibleOff')}
                          />
                        </Form.Item>
                        {hidden && <Tag color="warning">{t('workspace.hidden')}</Tag>}
                        <Button
                          size="small"
                          type="text"
                          icon={<ArrowUpOutlined />}
                          aria-label={t('workspace.moveUp')}
                          disabled={!canMove(field.name, fields.length, 'up')}
                          onClick={() => moveMenuRow(field.name, 'up')}
                        />
                        <Button
                          size="small"
                          type="text"
                          icon={<ArrowDownOutlined />}
                          aria-label={t('workspace.moveDown')}
                          disabled={!canMove(field.name, fields.length, 'down')}
                          onClick={() => moveMenuRow(field.name, 'down')}
                        />
                        <Button type="link" danger onClick={() => remove(field.name)}>
                          {t('common.delete')}
                        </Button>
                      </Space>
                    );
                  })}
                  {fields.length < MAX_MENU_CONFIG_ITEMS && (
                    <Button
                      type="dashed"
                      onClick={() => add({ path: '', visible: true, group_key: '' })}
                    >
                      {t('workspace.addMenuItem')}
                    </Button>
                  )}
                </div>
              )}
            </Form.List>
          </Form.Item>

          <div data-testid="menu-preview">
            <Divider orientation="left" orientationMargin={0} plain style={{ marginTop: 0 }}>
              {t('workspace.preview')}
            </Divider>
            <Space size={4} wrap style={{ marginBottom: 8 }}>
              <Tag color="green">
                {t('workspace.visibleCount', { value: preview.visibleCount })}
              </Tag>
              <Tag color={preview.hiddenCount > 0 ? 'warning' : 'default'}>
                {t('workspace.hiddenCount', { value: preview.hiddenCount })}
              </Tag>
            </Space>
            {preview.visibleCount === 0 ? (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                style={{ margin: '8px 0' }}
                description={
                  preview.total > 0 ? t('workspace.allHidden') : t('workspace.previewEmpty')
                }
              />
            ) : (
              <div style={{ maxHeight: 180, overflowY: 'auto' }}>
                {preview.groups.map((group) => (
                  <div key={group.key ?? 'ungrouped'} style={{ marginBottom: 8 }}>
                    <div style={{ fontWeight: 500, marginBottom: 4 }}>
                      {group.key ? menuGroupLabel(group.key) : t('workspace.noGroup')}
                    </div>
                    <Space size={[4, 4]} wrap>
                      {group.paths.map((path) => (
                        <Tag key={path} color="blue">
                          {t(`menu.${path}`)}
                        </Tag>
                      ))}
                    </Space>
                  </div>
                ))}
              </div>
            )}
          </div>
        </Form>
      </Modal>

      {/* 只读详情（PRD §9.1）：仅展示，不提供任何编辑/保存入口 */}
      <Modal
        open={detailOpen}
        title={t('workspace.detailTitle')}
        onCancel={closeDetail}
        width={760}
        destroyOnClose
        footer={<Button onClick={closeDetail}>{t('common.close')}</Button>}
      >
        {detailLoading || !viewing ? (
          <Skeleton active paragraph={{ rows: 6 }} />
        ) : (
          <>
            <Descriptions size="small" bordered column={2} style={{ marginBottom: 16 }}>
              <Descriptions.Item label={t('workspace.name')}>{viewing.name}</Descriptions.Item>
              <Descriptions.Item label={t('workspace.code')}>{viewing.code}</Descriptions.Item>
              <Descriptions.Item label={t('workspace.type')}>
                <Tag color={viewing.is_system ? 'blue' : 'default'}>
                  {viewing.is_system ? t('workspace.system') : t('workspace.custom')}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={t('workspace.status')}>
                <Tag color={viewing.is_active ? 'green' : 'default'}>
                  {viewing.is_active ? t('workspace.active') : t('workspace.inactive')}
                </Tag>
              </Descriptions.Item>
              <Descriptions.Item label={t('workspace.updatedAt')} span={2}>
                {formatMinute(viewing.updated_at)}
              </Descriptions.Item>
              <Descriptions.Item label={t('workspace.description')} span={2}>
                {viewing.description || '—'}
              </Descriptions.Item>
            </Descriptions>

            <Divider orientation="left" orientationMargin={0} plain style={{ marginTop: 0 }}>
              {t('workspace.menuConfig')}
            </Divider>
            {detailMenuRows.length === 0 ? (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={t('workspace.previewEmpty')}
              />
            ) : (
              <Table
                rowKey={(item) => String(item.order)}
                dataSource={detailMenuRows}
                columns={detailColumns}
                pagination={false}
                size="small"
                scroll={{ y: 320 }}
              />
            )}
          </>
        )}
      </Modal>
    </Card>
  );
};

export default WorkspaceTemplatePage;
