'use client';

import { useMutation, useQueryClient } from '@tanstack/react-query';

import { aiCreditKeys } from '@/entities/ai-credit';
import {
  checkoutSchema,
  plusKeys,
  restoreSchema,
  statusSchema,
  verificationSchema,
  type GatewayReturn,
  type PlusCheckout,
  type PlusRestore,
  type PlusStatus,
  type PlusVerification,
} from '@/entities/plus';
import { track } from '@/shared/analytics';
import { type ApiEnvelope, apiClient } from '@/shared/api';
import { getPaymentChannel } from '@/shared/billing';

/*
 * The Plus purchase actions (B-N2-04 + B-N2-05). The server prices everything:
 * the body never carries an amount. Every write that can change the tier
 * refreshes the whole `plus` cache (status, history, quotes).
 */

/** The build's payment channel as a body field: a store build pays through its store's gateway, the rest send none. */
function paymentChannelField(): { channel?: string } {
  const channel = getPaymentChannel();
  return channel ? { channel } : {};
}

export interface CheckoutInput {
  planId: number;
  /** A code already accepted by the preview, or null. */
  discountCode: string | null;
}

/** POST /plus/checkout — a pending invoice plus the gateway redirect (or a settled one at 100% off). */
export async function startCheckout({ planId, discountCode }: CheckoutInput): Promise<PlusCheckout> {
  const { data } = await apiClient.post<ApiEnvelope<unknown>>('/plus/checkout', {
    plan_id: planId,
    ...(discountCode ? { discount_code: discountCode } : {}),
    ...paymentChannelField(),
  });
  return checkoutSchema.parse(data.data);
}

/**
 * Sends the browser to the gateway. Only an absolute http(s) URL from the API
 * is followed — anything else is a broken response, not a place to go.
 */
export function goToGateway(url: string): boolean {
  if (!/^https?:\/\//i.test(url)) return false;
  window.location.assign(url);
  return true;
}

/**
 * POST /plus/credit-packs/checkout — a pending pack invoice plus the gateway redirect (same shape as a plan
 * checkout). The server prices it; no discount code for packs.
 */
export async function startPackCheckout(packId: number): Promise<PlusCheckout> {
  const { data } = await apiClient.post<ApiEnvelope<unknown>>('/plus/credit-packs/checkout', {
    pack_id: packId,
    ...paymentChannelField(),
  });
  return checkoutSchema.parse(data.data);
}

export function useCreditPackCheckout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: startPackCheckout,
    onSuccess: (result) => (result.payment ? undefined : void queryClient.invalidateQueries({ queryKey: aiCreditKeys.all })),
  });
}

function useInvalidatePlus() {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: plusKeys.all });
    // A settled checkout starts a subscription, so the AI credit balance changed too.
    void queryClient.invalidateQueries({ queryKey: aiCreditKeys.all });
  };
}

export function useCheckout() {
  const invalidate = useInvalidatePlus();
  return useMutation({
    mutationFn: startCheckout,
    // A 100% discount settles at once; a pending invoice changes nothing yet.
    onSuccess: (result) => (result.payment ? undefined : invalidate()),
  });
}

/** POST /plus/verify — settles the invoice the gateway sent the user back with (idempotent). */
export function useVerifyPayment() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (ret: GatewayReturn): Promise<PlusVerification> => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>('/plus/verify', ret);
      return verificationSchema.parse(data.data);
    },
    onSuccess: (result) => {
      queryClient.setQueryData(plusKeys.status(), result.status);
      if (result.invoice.status === 'paid' && !result.alreadyVerified) {
        track({ name: 'plus_purchase', props: { plan_months: Math.min(12, Math.max(1, result.invoice.durationMonths)) } });
      }
      void queryClient.invalidateQueries({ queryKey: plusKeys.history() });
      // A paid plan renews the period's credits and a paid pack adds extra ones: the balance changed either way.
      if (result.invoice.status === 'paid') void queryClient.invalidateQueries({ queryKey: aiCreditKeys.all });
    },
  });
}

function useStatusWrite(path: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<PlusStatus> => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>(path);
      return statusSchema.parse(data.data);
    },
    onSuccess: (status) => {
      queryClient.setQueryData(plusKeys.status(), status);
      void queryClient.invalidateQueries({ queryKey: plusKeys.all });
      // The subscription changed, so did the AI credit balance the gate reads (FE20-5).
      void queryClient.invalidateQueries({ queryKey: aiCreditKeys.all });
    },
  });
}

/** POST /plus/cancel — auto-renew off; Plus stays until the period ends. */
export function useCancelPlus() {
  return useStatusWrite('/plus/cancel');
}

/** POST /plus/trial/start — the one free trial. */
export function useStartTrial() {
  return useStatusWrite('/plus/trial/start');
}

/** POST /plus/restore — re-checks pending checkouts with the gateway. */
export function useRestorePlus() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<PlusRestore> => {
      const { data } = await apiClient.post<ApiEnvelope<unknown>>('/plus/restore');
      return restoreSchema.parse(data.data);
    },
    onSuccess: (result) => {
      queryClient.setQueryData(plusKeys.status(), result.status);
      void queryClient.invalidateQueries({ queryKey: plusKeys.all });
      // The subscription changed, so did the AI credit balance the gate reads (FE20-5).
      void queryClient.invalidateQueries({ queryKey: aiCreditKeys.all });
    },
  });
}
