import { describe, expect, it } from 'vitest';
import type { PublishGraphData } from '@/types/workflow';
import { UnknownNodeTypeError, fromBackendGraph, toPublishGraph } from './graphMapper';

type BackendNode = PublishGraphData['nodes'][number];

function node(id: string, type: string, config: Record<string, unknown> = {}): BackendNode {
  return {
    id,
    type,
    position: { x: 0, y: 0 },
    data: { name: id, label: id, config: config as BackendNode['data']['config'] },
  };
}

function graph(nodes: BackendNode[], edges: PublishGraphData['edges'] = []): PublishGraphData {
  return { nodes, edges };
}

describe('fromBackendGraph 并行网关', () => {
  it('fork 节点重载为并行节点，往返发布仍是 parallel_gateway', () => {
    const loaded = fromBackendGraph(
      graph([
        node('fork', 'parallel_gateway', { branchCount: 2, branchLabels: ['分支A', '分支B'], kind: 'fork' }),
      ]),
    );
    expect(loaded.nodes[0].type).toBe('parallel');
    expect(toPublishGraph(loaded).nodes[0].type).toBe('parallel_gateway');
  });

  it('join 节点按 config.kind 重载为合并节点', () => {
    const loaded = fromBackendGraph(
      graph([node('join', 'parallel_gateway', { branchCount: 2, branchLabels: [], kind: 'join' })]),
    );
    expect(loaded.nodes[0].type).toBe('merge');
  });

  it('缺省 kind 的汇聚节点按入边数归并为合并节点', () => {
    const loaded = fromBackendGraph(
      graph([node('join', 'parallel_gateway', { branchCount: 2, branchLabels: [] })], [
        { id: 'e1', source: 'a', target: 'join' },
        { id: 'e2', source: 'b', target: 'join' },
      ]),
    );
    expect(loaded.nodes[0].type).toBe('merge');
  });

  it('缺省 kind 且单入边的分流节点保持并行节点', () => {
    const loaded = fromBackendGraph(
      graph([node('fork', 'parallel_gateway', { branchCount: 2, branchLabels: [] })], [
        { id: 'e1', source: 'fork', target: 'a' },
      ]),
    );
    expect(loaded.nodes[0].type).toBe('parallel');
  });

  it('合并节点发布时写入 kind=join', () => {
    const loaded = fromBackendGraph(
      graph([node('join', 'parallel_gateway', { branchCount: 2, branchLabels: [], kind: 'join' })]),
    );
    const published = toPublishGraph(loaded);
    expect(published.nodes[0].type).toBe('parallel_gateway');
    expect((published.nodes[0].data.config as { kind?: string }).kind).toBe('join');
  });
});

describe('fromBackendGraph 未知节点类型', () => {
  it('未知类型抛错而不是降级为审批', () => {
    expect(() => fromBackendGraph(graph([node('svc', 'service_task')]))).toThrow(UnknownNodeTypeError);
  });

  it('错误信息包含节点类型与节点 id', () => {
    const call = () => fromBackendGraph(graph([node('svc', 'service_task')]));
    try {
      call();
    } catch (err) {
      expect(err).toBeInstanceOf(UnknownNodeTypeError);
      const unknown = err as UnknownNodeTypeError;
      expect(unknown.nodeType).toBe('service_task');
      expect(unknown.nodeID).toBe('svc');
      expect(unknown.message).toContain('service_task');
      expect(unknown.message).toContain('svc');
      return;
    }
    throw new Error('未抛出 UnknownNodeTypeError，未知节点被静默降级');
  });
});
