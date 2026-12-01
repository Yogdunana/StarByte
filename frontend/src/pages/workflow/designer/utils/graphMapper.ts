import { tx } from '@/i18n/text';
import type {
  DesignerNodeType,
  FlowGraphData,
  FlowNode,
  ParallelConfig,
  PublishGraphData,
} from '@/types/workflow';

const TO_BACKEND: Record<DesignerNodeType, string> = {
  start: 'start',
  end: 'end',
  approval: 'approval',
  condition: 'exclusive_gateway',
  parallel: 'parallel_gateway',
  merge: 'parallel_gateway',
  timer: 'timer',
  notify: 'notification_task',
};

const FROM_BACKEND: Record<string, DesignerNodeType> = {
  start: 'start',
  end: 'end',
  approval: 'approval',
  exclusive_gateway: 'condition',
  notification_task: 'notify',
  timer: 'timer',
  notify: 'notify',
  condition: 'condition',
  parallel: 'parallel',
  merge: 'merge',
};

function isDesignerType(value: string): value is DesignerNodeType {
  return value in TO_BACKEND;
}

/** 后端节点类型无法映射到设计器节点：加载即失败，避免保存时改写原节点类型。 */
export class UnknownNodeTypeError extends Error {
  constructor(
    readonly nodeType: string,
    readonly nodeID: string,
  ) {
    super(
      tx('未知的节点类型「{{value0}}」（节点 {{value1}}），已停止加载以避免保存时破坏流程', {
        value0: nodeType,
        value1: nodeID,
      }),
    );
    this.name = 'UnknownNodeTypeError';
  }
}

function toDesignerType(node: FlowNode | PublishGraphData['nodes'][number]): DesignerNodeType {
  if (isDesignerType(node.type)) {
    return node.type;
  }
  if (node.type === 'exclusive_gateway') {
    return 'condition';
  }
  if (node.type === 'notification_task') {
    return 'notify';
  }
  if (node.type === 'parallel_gateway') {
    const kind = (node.data.config as ParallelConfig | undefined)?.kind;
    return kind === 'join' ? 'merge' : 'parallel';
  }
  const mapped = FROM_BACKEND[node.type];
  if (mapped) {
    return mapped;
  }
  throw new UnknownNodeTypeError(String(node.type), node.id);
}

function mapPublishNode(node: FlowNode): PublishGraphData['nodes'][number] {
  const config =
    node.type === 'merge'
      ? { ...(node.data.config as ParallelConfig), kind: 'join' as const }
      : node.data.config;
  return {
    id: node.id,
    type: TO_BACKEND[node.type],
    position: node.position,
    data: {
      ...node.data,
      label: node.data.name,
      config,
    },
  };
}

/** 发布前：短名 → 后端引擎类型 */
export function toPublishGraph(graph: FlowGraphData): PublishGraphData {
  return {
    nodes: graph.nodes.map(mapPublishNode),
    edges: graph.edges,
  };
}

function mapLoadedNode(node: FlowNode | PublishGraphData['nodes'][number]): FlowNode {
  const type = toDesignerType(node);
  const name = node.data.name || node.data.label || NODE_FALLBACK[type];
  return {
    ...node,
    type,
    data: {
      ...node.data,
      name,
      label: name,
      config: node.data.config ?? {},
    },
  };
}

const NODE_FALLBACK: Record<DesignerNodeType, string> = {
  get start() {
    return tx('开始');
  },
  get end() {
    return tx('结束');
  },
  get approval() {
    return tx('审批');
  },
  get condition() {
    return tx('条件');
  },
  get parallel() {
    return tx('并行');
  },
  get merge() {
    return tx('合并');
  },
  get timer() {
    return tx('定时器');
  },
  get notify() {
    return tx('通知');
  },
};

/** 加载已发布版本：后端类型 → 短名 */
export function fromBackendGraph(graph: FlowGraphData | PublishGraphData): FlowGraphData {
  return {
    nodes: graph.nodes.map((node) => {
      const mapped = mapLoadedNode(node);
      if (
        node.type === 'parallel_gateway' &&
        graph.edges.filter((edge) => edge.target === node.id).length > 1
      )
        mapped.type = 'merge';
      return mapped;
    }),
    edges: graph.edges,
  };
}
