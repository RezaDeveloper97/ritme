'use client';

import { type MutationOptions, type QueryClient, useMutation, useQueryClient } from '@tanstack/react-query';

import { type ApiEnvelope, apiClient } from '@/shared/api';
import { type Appointment, appointmentSchema, careKeys } from '@/entities/care-reminder';
import { reminderKeys } from '@/entities/reminder';

import {
  type AppointmentInput,
  type AppointmentPatch,
  setPrepItemDone,
  toAppointmentBody,
  withForUser,
} from '../model/body';

/*
 * Create / update / delete / cancel an appointment and tick its prep list
 * (v13_AddAppointment, v13_AppointmentDetail). Every mutation invalidates
 * through `careKeys` — the lists, the detail and today's next appointment —
 * plus the legacy `/reminders` list, which shows the same rows.
 *
 * Privacy (§11): who/where/why of a doctor visit goes to the API only.
 */

function invalidate(queryClient: QueryClient, id?: number): void {
  void queryClient.invalidateQueries({ queryKey: careKeys.appointmentsAll() });
  void queryClient.invalidateQueries({ queryKey: careKeys.todayAll() });
  if (id !== undefined) void queryClient.invalidateQueries({ queryKey: careKeys.appointment(id) });
  void queryClient.invalidateQueries({ queryKey: reminderKeys.all });
}

/** «ثبت برای …» (B-N4-06): the owner a companion with edit records for; omitted = own record. */
export interface ForUser {
  forUserId?: number | null;
}

/** POST /care/appointments → 201 (`forUserId`: into that owner's list, edit grant required, else 403). */
export function useCreateAppointment() {
  const queryClient = useQueryClient();
  return useMutation<Appointment, unknown, AppointmentInput & ForUser>({
    mutationFn: async ({ forUserId, ...input }) => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>(
        '/care/appointments',
        withForUser(toAppointmentBody(input), forUserId),
      );
      return appointmentSchema.parse(data.data);
    },
    onSuccess: () => invalidate(queryClient),
  });
}

export interface UpdateAppointmentVars extends ForUser {
  id: number;
  patch: AppointmentPatch;
}

/** PUT /care/appointments/{id} — partial (also the reminder switch: `{isActive}`; `forUserId`: the owner's record). */
export function useUpdateAppointment() {
  const queryClient = useQueryClient();
  return useMutation<Appointment, unknown, UpdateAppointmentVars>({
    mutationFn: async ({ id, patch, forUserId }) => {
      const { data } = await apiClient.put<ApiEnvelope<unknown>>(
        `/care/appointments/${id}`,
        withForUser(toAppointmentBody(patch), forUserId),
      );
      return appointmentSchema.parse(data.data);
    },
    onSuccess: (_data, { id }) => invalidate(queryClient, id),
  });
}

/** POST /care/appointments/{id}/cancel — status=cancelled, reminder off, row kept. */
export function useCancelAppointment() {
  const queryClient = useQueryClient();
  return useMutation<void, unknown, number>({
    mutationFn: async (id) => {
      await apiClient.post(`/care/appointments/${id}/cancel`);
    },
    onSuccess: (_data, id) => invalidate(queryClient, id),
  });
}

export interface TogglePrepItemVars {
  appointment: Appointment;
  itemId: string;
  done: boolean;
}

/**
 * Ticks/unticks one prep item, optimistically on the detail cache, through the
 * per-item `PATCH /care/appointments/{id}/prep/{itemId}` — so a quick second
 * tick can never overwrite the first with a stale whole list. Ticks run one at
 * a time (`scope`), and a failed one reverts only its own item: a snapshot
 * taken before it would also hide a later tick.
 */
export function togglePrepItemOptions(queryClient: QueryClient): MutationOptions<void, unknown, TogglePrepItemVars> {
  const setItem = (id: number, itemId: string, done: boolean) =>
    queryClient.setQueryData<Appointment>(careKeys.appointment(id), (current) =>
      current ? { ...current, prep: setPrepItemDone(current.prep, itemId, done) } : current,
    );
  return {
    scope: { id: 'appointment-prep' },
    mutationFn: async ({ appointment, itemId, done }) => {
      await apiClient.patch(`/care/appointments/${appointment.id}/prep/${encodeURIComponent(itemId)}`, { done });
    },
    onMutate: async ({ appointment, itemId, done }) => {
      await queryClient.cancelQueries({ queryKey: careKeys.appointment(appointment.id) });
      setItem(appointment.id, itemId, done);
    },
    onError: (_error, { appointment, itemId, done }) => setItem(appointment.id, itemId, !done),
    onSettled: (_data, _error, { appointment }) => invalidate(queryClient, appointment.id),
  };
}

export function useTogglePrepItem() {
  const queryClient = useQueryClient();
  return useMutation(togglePrepItemOptions(queryClient));
}
