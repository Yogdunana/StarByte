import { beforeEach, describe, expect, it, vi } from 'vitest';

const { get, downloadBlob } = vi.hoisted(() => ({
  get: vi.fn(),
  downloadBlob: vi.fn(),
}));

vi.mock('./request', () => ({ default: { get } }));
vi.mock('@/utils/download', () => ({ downloadBlob }));

import { exportFinance } from './finance';

describe('exportFinance', () => {
  beforeEach(() => {
    get.mockReset();
    downloadBlob.mockReset();
    get.mockResolvedValue({ data: new Blob(['xlsx']), headers: {} });
  });

  it('按列表筛选请求 blob 并下载 Excel', async () => {
    await exportFinance({ keyword: '会费', direction: 2 });

    expect(get).toHaveBeenCalledWith('/finance/export', {
      params: { keyword: '会费', direction: 2, format: 'excel' },
      responseType: 'blob',
    });
    expect(downloadBlob).toHaveBeenCalledTimes(1);
    expect(downloadBlob.mock.calls[0][1]).toBe('finance_records.xlsx');
  });

  it('format=csv 时使用 csv 后缀', async () => {
    await exportFinance({ format: 'csv' });

    expect(downloadBlob.mock.calls[0][1]).toBe('finance_records.csv');
  });
});
