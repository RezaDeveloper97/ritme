import { beforeEach, describe, expect, it, vi } from 'vitest';

const apiDelete = vi.fn();
const apiPut = vi.fn();
const apiPost = vi.fn();
const statusOf = (e: unknown) => (e as { status?: number }).status;

vi.mock('@/shared/api', () => ({
  apiClient: { delete: apiDelete, put: apiPut, post: apiPost },
  getApiErrorStatus: statusOf,
  invalidateCycleDependents: vi.fn(),
}));
vi.mock('@/shared/session', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  isAuthenticated: () => true,
}));

const { applyReconcilePlan } = await import('./mutations');

describe('applyReconcilePlan', () => {
  beforeEach(() => {
    apiDelete.mockReset();
    apiPut.mockReset().mockResolvedValue({});
    apiPost.mockReset().mockResolvedValue({});
  });

  const plan = { deletes: [4], updates: [{ id: 3, start: '2026-10-01', end: '2026-10-09' }], creates: [] };

  it('treats a 404 on a delete as done (a retry after a half-applied run) and goes on', async () => {
    apiDelete.mockRejectedValue({ status: 404 });
    await applyReconcilePlan(plan);
    expect(apiPut).toHaveBeenCalledWith('/cycle/period/3', { start_date: '2026-10-01', end_date: '2026-10-09' });
  });

  it('stops on any other delete failure', async () => {
    apiDelete.mockRejectedValue({ status: 500 });
    await expect(applyReconcilePlan(plan)).rejects.toEqual({ status: 500 });
    expect(apiPut).not.toHaveBeenCalled();
  });
});
