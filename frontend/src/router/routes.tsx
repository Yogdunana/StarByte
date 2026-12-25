import { tx, useLocale } from '@/i18n/text';
import React, { lazy, Suspense } from 'react';
import { Navigate } from 'react-router-dom';
import type { RouteObject } from 'react-router-dom';
import { useTranslation } from 'react-i18next';

// 布局组件
import MainLayout from '@/layouts/MainLayout/MainLayout';
import PublicLayout from '@/layouts/PublicLayout';

// 路由守卫
import AuthRoute from '@/router/guards/AuthRoute';
import PermissionRoute from '@/router/guards/PermissionRoute';

// 页面组件
const Login = lazy(() => import('@/pages/login/Login'));
const CasCallback = lazy(() => import('@/pages/login/CasCallback'));
const CasRegister = lazy(() => import('@/pages/login/CasRegister'));
const VerifyEmail = lazy(() => import('@/pages/login/VerifyEmail'));
const Dashboard = lazy(() => import('@/pages/dashboard/Dashboard'));
const BigScreenPage = lazy(() => import('@/pages/dashboard/bigscreen/BigScreenPage'));
const UserList = lazy(() => import('@/pages/user/UserList'));
const RolePage = lazy(() => import('@/pages/system/role/RolePage'));
const PermissionPage = lazy(() => import('@/pages/system/permission/PermissionPage'));
const ProfileMePage = lazy(() => import('@/pages/user/ProfileMePage'));
const AccountSettingsPage = lazy(() => import('@/pages/user/AccountSettingsPage'));
const NotificationList = lazy(() => import('@/pages/notification/NotificationList'));
const TemplateList = lazy(() => import('@/pages/notification/TemplateList'));
const AuditList = lazy(() => import('@/pages/system/audit/AuditList'));
const DepartmentPage = lazy(() => import('@/pages/system/department/DepartmentPage'));
const ConfigPage = lazy(() => import('@/pages/system/config/ConfigPage'));
const DictPage = lazy(() => import('@/pages/system/dict/DictPage'));
const SessionPage = lazy(() => import('@/pages/system/session/SessionPage'));
const ExportPage = lazy(() => import('@/pages/system/export/ExportPage'));
const CachePage = lazy(() => import('@/pages/system/cache/CachePage'));
const SchedulerPage = lazy(() => import('@/pages/system/scheduler/SchedulerPage'));
const SearchPage = lazy(() => import('@/pages/system/search/SearchPage'));
const MemberImportPage = lazy(() => import('@/pages/system/member-import/MemberImportPage'));
const FileList = lazy(() => import('@/pages/file/FileList'));
const ApplicationPage = lazy(() => import('@/pages/member/application/ApplicationPage'));
const ProfilePage = lazy(() => import('@/pages/member/profile/ProfilePage'));
const InterviewSessionPage = lazy(() => import('@/pages/interview/SessionPage'));
const InterviewScorePage = lazy(() => import('@/pages/interview/ScorePage'));
const InterviewMyPage = lazy(() => import('@/pages/interview/MyInterviewPage'));
const InterviewStatsPage = lazy(() => import('@/pages/interview/StatsPage'));
const InterviewCheckinPage = lazy(() => import('@/pages/interview/CheckinPage'));
const MeetingListPage = lazy(() => import('@/pages/meeting/ListPage'));
const MeetingDetailPage = lazy(() => import('@/pages/meeting/DetailPage'));
const MeetingCheckinPage = lazy(() => import('@/pages/meeting/CheckinPage'));
const MeetingWeightPage = lazy(() => import('@/pages/meeting/WeightPage'));
const ActivityListPage = lazy(() => import('@/pages/activity/ListPage'));
const ActivityDetailPage = lazy(() => import('@/pages/activity/DetailPage'));
const ActivityCheckinPage = lazy(() => import('@/pages/activity/CheckinPage'));
const TaskListPage = lazy(() => import('@/pages/task/ListPage'));
const TaskBoardPage = lazy(() => import('@/pages/task/BoardPage'));
const TaskMyPage = lazy(() => import('@/pages/task/MyPage'));
const InternshipListPage = lazy(() => import('@/pages/internship/ListPage'));
const InternshipMyPage = lazy(() => import('@/pages/internship/MyPage'));
const InternshipStatsPage = lazy(() => import('@/pages/internship/StatsPage'));
const WorkflowTodo = lazy(() => import('@/pages/workflow/runtime/TodoPage'));
const WorkflowInstances = lazy(() => import('@/pages/workflow/runtime/InstancePage'));
const WorkflowDesigner = lazy(() => import('@/pages/workflow/designer/DesignerPage'));
const StatsOverviewPage = lazy(() => import('@/pages/stats/OverviewPage'));
const FormListPage = lazy(() => import('@/pages/form-designer/ListPage'));
const FormDesignerPage = lazy(() => import('@/pages/form-designer/DesignerPage'));
const FormFillPage = lazy(() => import('@/pages/form-designer/FillPage'));
const FormSubmissionsPage = lazy(() => import('@/pages/form-designer/SubmissionsPage'));
const FinancePage = lazy(() => import('@/pages/finance/FinancePage'));
const DisciplinePage = lazy(() => import('@/pages/discipline/DisciplinePage'));
const ContractPage = lazy(() => import('@/pages/contract/ContractPage'));
const SchedulePage = lazy(() => import('@/pages/schedule/CalendarPage'));
const AnnouncementListPage = lazy(() => import('@/pages/announcement/ListPage'));
const AnnouncementDetailPage = lazy(() => import('@/pages/announcement/DetailPage'));
const LeaveMyPage = lazy(() => import('@/pages/leave/MyPage'));
const LeaveListPage = lazy(() => import('@/pages/leave/ListPage'));
const LeaveStatsPage = lazy(() => import('@/pages/leave/StatsPage'));
const MonitorPage = lazy(() => import('@/pages/monitor/MonitorPage'));
const BackupPage = lazy(() => import('@/pages/backup/BackupPage'));
const AboutUsPage = lazy(() => import('@/pages/public/AboutUsPage'));
const AboutLanding = lazy(() => import('@/pages/public/AboutLanding'));
const DocsIndexPage = lazy(() => import('@/pages/public/DocsIndexPage'));
const PublicDocPage = lazy(() => import('@/pages/public/DocPage'));
const KnowledgeAdminPage = lazy(() => import('@/pages/knowledge/AdminPage'));
const FeaturePage = lazy(() => import('@/pages/system/features/FeaturePage'));
const WorkspaceTemplatePage = lazy(
  () => import('@/pages/system/workspace-templates/WorkspaceTemplatePage'),
);
const MenuPrefsPage = lazy(() => import('@/pages/settings/menu-prefs/MenuPrefsPage'));
const MemberPortalPage = lazy(() => import('@/pages/member/portal/PortalPage'));
const Forbidden = lazy(() => import('@/pages/error/Forbidden'));
const NotFound = lazy(() => import('@/pages/error/NotFound'));

const LoadingFallback: React.FC = () => {
  useLocale();
  const { t } = useTranslation();
  return <div style={{ padding: 24, textAlign: 'center' }}>{t('common.loading')}</div>;
};

// 懒加载包装器（无权限守卫）
const lazyWrap = (Component: React.LazyExoticComponent<React.FC>) => (
  <Suspense fallback={<LoadingFallback />}>
    <Component />
  </Suspense>
);

// 带权限守卫的懒加载包装器
const lazyGuarded = (Component: React.LazyExoticComponent<React.FC>, permission?: string) => {
  const element = lazyWrap(Component);
  return permission ? (
    <PermissionRoute permission={permission}>{element}</PermissionRoute>
  ) : (
    element
  );
};

// 带权限守卫的内联元素包装器

// 路由元信息类型
export interface RouteMeta {
  title?: string;
  icon?: string;
  permission?: string; // 权限码
  public?: boolean; // 是否公开页面（不需要登录）
  hidden?: boolean; // 是否在菜单中隐藏
  featureFlag?: string; // 特性开关，未命中则隐藏菜单
}

// 扩展 RouteObject 类型
export interface AppRouteObject extends Omit<RouteObject, 'children'> {
  meta?: RouteMeta;
  children?: AppRouteObject[];
}

const routes: AppRouteObject[] = [
  {
    path: '/',
    element: lazyWrap(Login),
    meta: {
      get title() {
        return tx('登录');
      },
      public: true,
      hidden: true,
    },
  },
  {
    path: '/login',
    element: lazyWrap(Login),
    meta: {
      get title() {
        return tx('登录');
      },
      public: true,
      hidden: true,
    },
  },
  {
    path: '/login/cas',
    element: lazyWrap(CasCallback),
    meta: {
      get title() {
        return tx('统一认证');
      },
      public: true,
      hidden: true,
    },
  },
  {
    path: '/register/cas',
    element: lazyWrap(CasRegister),
    meta: {
      get title() {
        return tx('绑定账号');
      },
      public: true,
      hidden: true,
    },
  },
  {
    path: '/verify-email',
    element: lazyWrap(VerifyEmail),
    meta: {
      get title() {
        return tx('激活账号');
      },
      public: true,
      hidden: true,
    },
  },
  {
    element: <PublicLayout />,
    children: [
      {
        path: 'about-us',
        element: lazyWrap(AboutLanding),
        meta: {
          get title() {
            return tx('关于我们');
          },
          public: true,
          hidden: true,
        },
      },
      {
        path: 'docs',
        element: lazyWrap(DocsIndexPage),
        meta: {
          get title() {
            return tx('文档');
          },
          public: true,
          hidden: true,
        },
      },
      {
        path: 'docs/:slug',
        element: lazyWrap(PublicDocPage),
        meta: {
          get title() {
            return tx('文档');
          },
          public: true,
          hidden: true,
        },
      },
      {
        path: ':slug',
        element: lazyWrap(AboutUsPage),
        meta: {
          get title() {
            return tx('页面');
          },
          public: true,
          hidden: true,
        },
      },
    ],
  },
  {
    path: '/dashboard/bigscreen',
    element: <AuthRoute>{lazyGuarded(BigScreenPage, 'stats:read')}</AuthRoute>,
    meta: {
      get title() {
        return tx('数据大屏');
      },
      hidden: true,
      permission: 'stats:read',
    },
  },
  {
    element: (
      <AuthRoute>
        <MainLayout />
      </AuthRoute>
    ),
    children: [
      {
        path: '403',
        element: lazyWrap(Forbidden),
        meta: {
          get title() {
            return tx('无权限');
          },
          hidden: true,
        },
      },
      {
        path: 'dashboard',
        element: lazyGuarded(Dashboard),
        meta: {
          get title() {
            return tx('工作台');
          },
          icon: 'DashboardOutlined',
        },
      },
      {
        path: 'user',
        meta: {
          get title() {
            return tx('用户管理');
          },
          icon: 'UserOutlined',
        },
        children: [
          {
            index: true,
            path: 'list',
            element: lazyGuarded(UserList, 'user:read'),
            meta: {
              get title() {
                return tx('用户列表');
              },
              permission: 'user:read',
            },
          },
          {
            path: 'profile',
            element: lazyWrap(ProfileMePage),
            meta: {
              get title() {
                return tx('个人中心');
              },
              hidden: true,
            },
          },
          {
            path: 'settings',
            element: lazyWrap(AccountSettingsPage),
            meta: {
              get title() {
                return tx('账号设置');
              },
              hidden: true,
            },
          },
        ],
      },
      {
        path: 'notification',
        meta: {
          get title() {
            return tx('通知管理');
          },
          icon: 'BellOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyWrap(NotificationList),
            meta: {
              get title() {
                return tx('通知列表');
              },
            },
          },
          {
            path: 'templates',
            element: lazyGuarded(TemplateList, 'notification:template:read'),
            meta: {
              get title() {
                return tx('模板管理');
              },
              permission: 'notification:template:read',
            },
          },
        ],
      },
      {
        path: 'member',
        meta: {
          get title() {
            return tx('会员管理');
          },
          icon: 'TeamOutlined',
        },
        children: [
          {
            path: 'applications',
            element: <Navigate to="/member/application" replace />,
            meta: { hidden: true },
          },
          {
            path: 'application',
            element: lazyWrap(ApplicationPage),
            meta: {
              get title() {
                return tx('入会申请');
              },
            },
          },
          {
            path: 'list',
            element: lazyGuarded(ProfilePage, 'member:read'),
            meta: {
              get title() {
                return tx('会员档案');
              },
              permission: 'member:read',
            },
          },
          {
            path: 'portal',
            element: lazyWrap(MemberPortalPage),
            meta: {
              get title() {
                return tx('会员门户');
              },
              featureFlag: 'membership.portal',
            },
          },
        ],
      },
      {
        path: 'interview',
        meta: {
          get title() {
            return tx('面试管理');
          },
          icon: 'ScheduleOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(InterviewSessionPage, 'interview:read'),
            meta: {
              get title() {
                return tx('面试安排');
              },
              permission: 'interview:read',
            },
          },
          {
            path: 'score',
            element: lazyGuarded(InterviewScorePage, 'interview:evaluate'),
            meta: {
              get title() {
                return tx('面试评分');
              },
              permission: 'interview:evaluate',
            },
          },
          {
            path: 'my',
            element: lazyWrap(InterviewMyPage),
            meta: {
              get title() {
                return tx('我的面试');
              },
            },
          },
          {
            path: 'stats',
            element: lazyGuarded(InterviewStatsPage, 'interview:read'),
            meta: {
              get title() {
                return tx('面试统计');
              },
              permission: 'interview:read',
            },
          },
          {
            path: 'checkin',
            element: lazyWrap(InterviewCheckinPage),
            meta: {
              get title() {
                return tx('面试签到');
              },
            },
          },
        ],
      },
      {
        path: 'meeting',
        meta: {
          get title() {
            return tx('会议管理');
          },
          icon: 'CalendarOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(MeetingListPage, 'meeting:read'),
            meta: {
              get title() {
                return tx('会议列表');
              },
              permission: 'meeting:read',
            },
          },
          {
            path: 'vote',
            element: lazyGuarded(MeetingWeightPage, 'meeting:manage'),
            meta: {
              get title() {
                return tx('投票权重');
              },
              permission: 'meeting:manage',
            },
          },
          {
            path: 'checkin',
            element: lazyWrap(MeetingCheckinPage),
            meta: {
              get title() {
                return tx('会议签到');
              },
              hidden: true,
            },
          },
          {
            path: ':id',
            element: lazyGuarded(MeetingDetailPage, 'meeting:read'),
            meta: {
              get title() {
                return tx('会议详情');
              },
              permission: 'meeting:read',
              hidden: true,
            },
          },
        ],
      },
      {
        path: 'activity',
        meta: {
          get title() {
            return tx('活动管理');
          },
          icon: 'CalendarOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(ActivityListPage, 'activity:read'),
            meta: {
              get title() {
                return tx('活动列表');
              },
              permission: 'activity:read',
            },
          },
          {
            path: 'checkin',
            element: lazyWrap(ActivityCheckinPage),
            meta: {
              get title() {
                return tx('活动签到');
              },
              hidden: true,
            },
          },
          {
            path: ':id',
            element: lazyGuarded(ActivityDetailPage, 'activity:read'),
            meta: {
              get title() {
                return tx('活动详情');
              },
              permission: 'activity:read',
              hidden: true,
            },
          },
        ],
      },
      {
        path: 'schedule',
        element: lazyGuarded(SchedulePage, 'schedule:read'),
        meta: {
          get title() {
            return tx('日程日历');
          },
          icon: 'CarryOutOutlined',
          permission: 'schedule:read',
        },
      },
      {
        path: 'knowledge',
        element: lazyGuarded(KnowledgeAdminPage, 'doc:read'),
        meta: {
          get title() {
            return tx('知识库');
          },
          icon: 'BookOutlined',
          permission: 'doc:read',
        },
      },
      {
        path: 'announcement',
        meta: {
          get title() {
            return tx('公告中心');
          },
          icon: 'NotificationOutlined',
          featureFlag: 'announcement.feed',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(AnnouncementListPage, 'announcement:read'),
            meta: {
              get title() {
                return tx('公告列表');
              },
              permission: 'announcement:read',
              featureFlag: 'announcement.feed',
            },
          },
          {
            path: ':id',
            element: lazyGuarded(AnnouncementDetailPage, 'announcement:read'),
            meta: {
              get title() {
                return tx('公告详情');
              },
              permission: 'announcement:read',
              hidden: true,
            },
          },
        ],
      },
      {
        path: 'task',
        meta: {
          get title() {
            return tx('任务流转');
          },
          icon: 'CheckCircleOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(TaskListPage, 'task:read'),
            meta: {
              get title() {
                return tx('任务列表');
              },
              permission: 'task:read',
            },
          },
          {
            path: 'board',
            element: lazyGuarded(TaskBoardPage, 'task:read'),
            meta: {
              get title() {
                return tx('任务看板');
              },
              permission: 'task:read',
            },
          },
          {
            path: 'my',
            element: lazyWrap(TaskMyPage),
            meta: {
              get title() {
                return tx('我的任务');
              },
            },
          },
        ],
      },
      {
        path: 'workflow',
        meta: {
          get title() {
            return tx('流程管理');
          },
          icon: 'ApartmentOutlined',
        },
        children: [
          {
            path: 'designer',
            element: lazyGuarded(WorkflowDesigner, 'workflow:read'),
            meta: {
              get title() {
                return tx('流程设计');
              },
              permission: 'workflow:read',
            },
          },
          {
            path: 'designer/:id',
            element: lazyGuarded(WorkflowDesigner, 'workflow:read'),
            meta: {
              get title() {
                return tx('流程设计');
              },
              permission: 'workflow:read',
              hidden: true,
            },
          },
          {
            path: 'instances',
            element: lazyWrap(WorkflowInstances),
            meta: {
              get title() {
                return tx('流程实例');
              },
            },
          },
          {
            path: 'todo',
            element: lazyWrap(WorkflowTodo),
            meta: {
              get title() {
                return tx('我的待办');
              },
            },
          },
        ],
      },
      {
        path: 'leave',
        meta: {
          get title() {
            return tx('请假管理');
          },
          icon: 'FieldTimeOutlined',
        },
        children: [
          {
            path: 'my',
            element: lazyWrap(LeaveMyPage),
            meta: {
              get title() {
                return tx('我的请假');
              },
            },
          },
          {
            path: 'list',
            element: lazyGuarded(LeaveListPage, 'leave:read'),
            meta: {
              get title() {
                return tx('请假待办');
              },
              permission: 'leave:read',
            },
          },
          {
            path: 'stats',
            element: lazyGuarded(LeaveStatsPage, 'leave:read'),
            meta: {
              get title() {
                return tx('请假统计');
              },
              permission: 'leave:read',
            },
          },
        ],
      },
      {
        path: 'internship',
        meta: {
          get title() {
            return tx('实习管理');
          },
          icon: 'ReadOutlined',
        },
        children: [
          {
            path: 'list',
            element: lazyGuarded(InternshipListPage, 'internship:read'),
            meta: {
              get title() {
                return tx('实习记录');
              },
              permission: 'internship:read',
            },
          },
          {
            path: 'my',
            element: lazyWrap(InternshipMyPage),
            meta: {
              get title() {
                return tx('我的实习');
              },
            },
          },
          {
            path: 'stats',
            element: lazyGuarded(InternshipStatsPage, 'internship:read'),
            meta: {
              get title() {
                return tx('实习统计');
              },
              permission: 'internship:read',
            },
          },
        ],
      },
      {
        path: 'finance',
        element: lazyGuarded(FinancePage, 'finance:read'),
        meta: {
          get title() {
            return tx('财务管理');
          },
          icon: 'DollarOutlined',
          permission: 'finance:read',
        },
      },
      {
        path: 'discipline',
        element: lazyGuarded(DisciplinePage, 'discipline:read'),
        meta: {
          get title() {
            return tx('纪律处分');
          },
          icon: 'AlertOutlined',
          permission: 'discipline:read',
        },
      },
      {
        path: 'contract',
        element: lazyGuarded(ContractPage, 'contract:read'),
        meta: {
          get title() {
            return tx('合同管理');
          },
          icon: 'FileProtectOutlined',
          permission: 'contract:read',
        },
      },
      {
        path: 'forms',
        meta: {
          get title() {
            return tx('动态表单');
          },
          icon: 'FormOutlined',
        },
        children: [
          {
            index: true,
            element: lazyWrap(FormListPage),
            meta: {
              get title() {
                return tx('表单列表');
              },
            },
          },
          {
            path: 'designer',
            element: lazyGuarded(FormDesignerPage, 'form:write'),
            meta: {
              get title() {
                return tx('表单设计');
              },
              permission: 'form:write',
              hidden: true,
            },
          },
          {
            path: 'designer/:id',
            element: lazyGuarded(FormDesignerPage, 'form:write'),
            meta: {
              get title() {
                return tx('表单设计');
              },
              permission: 'form:write',
              hidden: true,
            },
          },
          {
            path: ':id/fill',
            element: lazyGuarded(FormFillPage, 'form:submit'),
            meta: {
              get title() {
                return tx('填写表单');
              },
              permission: 'form:submit',
              hidden: true,
            },
          },
          {
            path: ':id/submissions',
            element: lazyGuarded(FormSubmissionsPage, 'form:read'),
            meta: {
              get title() {
                return tx('提交记录');
              },
              permission: 'form:read',
              hidden: true,
            },
          },
        ],
      },
      {
        path: 'monitor',
        element: lazyGuarded(MonitorPage, 'monitor:read'),
        meta: {
          get title() {
            return tx('运维监控');
          },
          icon: 'MonitorOutlined',
          permission: 'monitor:read',
        },
      },
      {
        path: 'backup',
        element: lazyGuarded(BackupPage, 'backup:read'),
        meta: {
          get title() {
            return tx('数据备份');
          },
          icon: 'CloudServerOutlined',
          permission: 'backup:read',
        },
      },
      {
        path: 'stats',
        meta: {
          get title() {
            return tx('数据统计');
          },
          icon: 'BarChartOutlined',
        },
        children: [
          {
            path: 'overview',
            element: lazyGuarded(StatsOverviewPage, 'stats:read'),
            meta: {
              get title() {
                return tx('统计概览');
              },
              permission: 'stats:read',
            },
          },
        ],
      },
      {
        path: 'files',
        element: lazyGuarded(FileList, 'file:read'),
        meta: {
          get title() {
            return tx('文件管理');
          },
          icon: 'FolderOutlined',
          permission: 'file:read',
        },
      },
      {
        path: 'system',
        meta: {
          get title() {
            return tx('系统管理');
          },
          icon: 'SettingOutlined',
        },
        children: [
          {
            path: 'role',
            element: lazyGuarded(RolePage, 'role:read'),
            meta: {
              get title() {
                return tx('角色管理');
              },
              permission: 'role:read',
            },
          },
          {
            path: 'permission',
            element: lazyGuarded(PermissionPage, 'permission:read'),
            meta: {
              get title() {
                return tx('权限管理');
              },
              permission: 'permission:read',
            },
          },
          {
            path: 'department',
            element: lazyGuarded(DepartmentPage, 'department:read'),
            meta: {
              get title() {
                return tx('部门管理');
              },
              permission: 'department:read',
            },
          },
          {
            path: 'audit',
            element: lazyGuarded(AuditList, 'audit:read'),
            meta: {
              get title() {
                return tx('审计日志');
              },
              permission: 'audit:read',
            },
          },
          {
            path: 'dict',
            element: lazyGuarded(DictPage, 'dict:read'),
            meta: {
              get title() {
                return tx('数据字典');
              },
              permission: 'dict:read',
            },
          },
          {
            path: 'config',
            element: lazyGuarded(ConfigPage, 'config:read'),
            meta: {
              get title() {
                return tx('系统配置');
              },
              permission: 'config:read',
            },
          },
          {
            path: 'sessions',
            element: lazyGuarded(SessionPage, 'session:read'),
            meta: {
              get title() {
                return tx('在线会话');
              },
              permission: 'session:read',
            },
          },
          {
            path: 'export',
            element: lazyGuarded(ExportPage, 'export:read'),
            meta: {
              get title() {
                return tx('打印导出');
              },
              permission: 'export:read',
            },
          },
          {
            path: 'cache',
            element: lazyGuarded(CachePage, 'cache:read'),
            meta: {
              get title() {
                return tx('缓存管理');
              },
              permission: 'cache:read',
            },
          },
          {
            path: 'scheduler',
            element: lazyGuarded(SchedulerPage, 'scheduler:read'),
            meta: {
              get title() {
                return tx('定时任务');
              },
              permission: 'scheduler:read',
            },
          },
          {
            path: 'search',
            element: lazyGuarded(SearchPage, 'search:read'),
            meta: {
              get title() {
                return tx('统一搜索');
              },
              permission: 'search:read',
            },
          },
          {
            path: 'member-import',
            element: lazyGuarded(MemberImportPage, 'member:manage'),
            meta: {
              get title() {
                return tx('成员批量录入');
              },
              permission: 'member:manage',
            },
          },
          {
            path: 'features',
            element: lazyGuarded(FeaturePage, 'feature:read'),
            meta: {
              get title() {
                return tx('特性开关');
              },
              permission: 'feature:read',
            },
          },
          {
            path: 'workspace-templates',
            element: lazyGuarded(WorkspaceTemplatePage, 'workspace:read'),
            meta: {
              get title() {
                return tx('工作空间模板');
              },
              permission: 'workspace:read',
            },
          },
        ],
      },
      {
        path: 'settings/menu-prefs',
        element: lazyGuarded(MenuPrefsPage, 'menu-prefs.preference.read'),
        meta: {
          get title() {
            return tx('菜单设置');
          },
          icon: 'SettingOutlined',
          permission: 'menu-prefs.preference.read',
        },
      },
      {
        path: '*',
        element: lazyWrap(NotFound),
        meta: {
          get title() {
            return tx('页面不存在');
          },
          hidden: true,
        },
      },
    ],
  },
  {
    path: '*',
    element: lazyWrap(NotFound),
    meta: {
      get title() {
        return tx('页面不存在');
      },
      hidden: true,
    },
  },
];

export default routes as RouteObject[];
