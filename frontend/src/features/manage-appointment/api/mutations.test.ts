import { MutationObserver, QueryClient } from '@tanstack/react-query';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { Appointment } from '@/entities/care-reminder';

const apiPatch = vi.fn();
const apiPut = vi.fn();

vi.mock('@/shared/api', () => ({ apiClient: { patch: apiPatch, put: apiPut } }));

const { careKeys } = await import('@/entities/care-reminder');
const { togglePrepItemOptions } = await import('./mutations');

const appointment = {
  id: 9,
  prep: [
    { id: 'a', text: 'A', done: false },
    { id: 'b', text: 'B', done: false },
  ],
} as unknown as Appointment;

function tick(queryClient: QueryClient, itemId: string, done = true) {
  return new MutationObserver(queryClient, togglePrepItemOptions(queryClient)).mutate({ appointment, itemId, done });
}

const doneOf = (queryClient: QueryClient) =>
  Object.fromEntries(
    (queryClient.getQueryData<Appointment>(careKeys.appointment(9))?.prep ?? []).map((p) => [p.id, p.done]),
  );

describe('togglePrepItemOptions', () => {
  beforeEach(() => {
    apiPatch.mockReset();
    apiPut.mockReset();
  });

  it('sends one item through the per-item PATCH, never the whole list', async () => {
    apiPatch.mockResolvedValue({});
    const queryClient = new QueryClient();
    queryClient.setQueryData(careKeys.appointment(9), appointment);

    await tick(queryClient, 'a');

    expect(apiPatch).toHaveBeenCalledWith('/care/appointments/9/prep/a', { done: true });
    expect(apiPut).not.toHaveBeenCalled();
  });

  it('a failed first tick reverts only its own item, keeping a second quick tick', async () => {
    let failFirst: (e: Error) => void = () => {};
    apiPatch
      .mockImplementationOnce(() => new Promise((_, reject) => (failFirst = reject)))
      .mockResolvedValueOnce({});
    const queryClient = new QueryClient();
    queryClient.setQueryData(careKeys.appointment(9), appointment);

    const first = tick(queryClient, 'a');
    const second = tick(queryClient, 'b');
    await vi.waitFor(() => expect(doneOf(queryClient)).toEqual({ a: true, b: true }));

    failFirst(new Error('offline'));
    await expect(first).rejects.toThrow('offline');
    await second;

    expect(doneOf(queryClient)).toEqual({ a: false, b: true });
    // Serialised: the second PATCH only went out after the first had settled.
    expect(apiPatch).toHaveBeenNthCalledWith(2, '/care/appointments/9/prep/b', { done: true });
  });
});
