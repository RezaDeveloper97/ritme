'use client';

import { useMutation, useQuery } from '@tanstack/react-query';
import { z } from 'zod';

import { api, translationsSchema } from '@/shared/api';

/**
 * The assistant playground (admin-api.md §19d) — super admins only. GET loads the departments (any state), the chat
 * models of the catalogue and the assistant slot's default; POST /chat answers one message of a transcript the
 * browser keeps (nothing is stored server-side) with its tokens and cost.
 */

const listsSchema = z.preprocess((v) => {
  const out: Record<string, string[]> = {};
  if (v && typeof v === 'object' && !Array.isArray(v)) {
    for (const [code, items] of Object.entries(v)) if (Array.isArray(items)) out[code] = items.filter((i): i is string => typeof i === 'string');
  }
  return out;
}, z.record(z.string(), z.array(z.string())));

export const playgroundDepartmentSchema = z.object({
  id: z.number(),
  code: z.string(),
  name: translationsSchema,
  is_active: z.boolean(),
  needs_review: z.boolean(),
  quick_replies: listsSchema,
  system_prompt: z.string(),
  guardrails: z.string().nullable(),
});
export type PlaygroundDepartment = z.infer<typeof playgroundDepartmentSchema>;

export const playgroundModelSchema = z.object({
  id: z.number(),
  code: z.string(),
  title: z.string(),
  provider: z.string(),
  upstream_model: z.string(),
  is_active: z.boolean(),
  configured: z.boolean(),
  input_price_milli: z.number(),
  output_price_milli: z.number(),
});
export type PlaygroundModel = z.infer<typeof playgroundModelSchema>;

const showSchema = z.object({
  departments: z.array(playgroundDepartmentSchema),
  models: z.array(playgroundModelSchema),
  default: z.object({ model_ids: z.array(z.number()), usable: z.boolean(), credit_cost: z.number() }),
  provider: z.string(),
  fake: z.boolean(),
  fx_rate: z.number().nullable(),
  limits: z.record(z.string(), z.number()),
});
export type PlaygroundSetup = z.infer<typeof showSchema>;

const attemptSchema = z.object({
  provider: z.string(),
  model: z.string(),
  input_tokens: z.number(),
  output_tokens: z.number(),
  cost_micros: z.number(),
  latency_ms: z.number(),
  ok: z.boolean(),
  estimated: z.boolean(),
});

export const chatResultSchema = z.object({
  reply: z.object({
    kind: z.string(), // 'assistant' | 'emergency' (the 115 card, no model call)
    text: z.string(),
    triage: z.string().nullable(),
    chips: z.array(z.string()),
    scope: z.enum(['in', 'out']).nullable(),
    guardrail: z.string().nullable(),
    finish: z.string().nullable(),
    emergency: z.boolean(),
    partial: z.boolean().optional().default(false),
    raw: z.string().optional().default(''),
  }),
  usage: z.object({
    attempts: z.array(attemptSchema),
    input_tokens: z.number(),
    output_tokens: z.number(),
    cost_micros: z.number(),
    latency_ms: z.number(),
  }),
  prompt: z.object({ system: z.string(), messages: z.number() }).nullable(),
});
export type ChatResult = z.infer<typeof chatResultSchema>;

export interface ChatTurn {
  role: 'user' | 'assistant';
  text: string;
}

export interface ChatInput {
  department_id: number;
  model_id: number | null;
  locale: string;
  draft: boolean;
  system_prompt?: string;
  guardrails?: string | null;
  messages: ChatTurn[];
}

export const playgroundKeys = { all: ['assistant-playground'] as const };

export function usePlayground() {
  return useQuery({
    queryKey: playgroundKeys.all,
    queryFn: ({ signal }) => api.get('/assistant/playground', { schema: showSchema, signal }),
  });
}

/** One answer (not cached: every call is a new model run). */
export function sendPlayground(input: ChatInput): Promise<ChatResult> {
  return api.post('/assistant/playground/chat', input, { schema: chatResultSchema });
}

export function useSendPlayground() {
  return useMutation({ mutationFn: sendPlayground });
}
