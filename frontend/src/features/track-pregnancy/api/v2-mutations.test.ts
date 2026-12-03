import { MutationObserver, QueryClient } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';

const apiPut = vi.fn();

vi.mock('@/shared/api', () => ({ apiClient: { put: apiPut, post: vi.fn() } }));

const { updateWeekStateOptions } = await import('./v2-mutations');

function tick(queryClient: QueryClient, keys: string[]) {
  return new MutationObserver(queryClient, updateWeekStateOptions(queryClient)).mutate({
    week: 12,
    state: { done_task_keys: keys },
  });
}

describe('updateWeekStateOptions', () => {
  it('sends quick ticks one after the other, so the newest list lands last', async () => {
    let finishFirst: () => void = () => {};
    apiPut
      .mockImplementationOnce(() => new Promise((resolve) => (finishFirst = () => resolve({ data: { data: null } }))))
      .mockResolvedValueOnce({ data: { data: null } });
    const queryClient = new QueryClient();

    const first = tick(queryClient, ['a']);
    const second = tick(queryClient, ['a', 'b']);
    await vi.waitFor(() => expect(apiPut).toHaveBeenCalledTimes(1));
    // The second PUT waits while the first is still in flight.
    await new Promise((r) => setTimeout(r, 20));
    expect(apiPut).toHaveBeenCalledTimes(1);

    finishFirst();
    await first;
    await second;
    expect(apiPut).toHaveBeenNthCalledWith(2, '/pregnancy/v2/weeks/12/state', { done_task_keys: ['a', 'b'] });
  });
});
