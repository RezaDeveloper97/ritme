'use client';

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { z } from 'zod';

import { api, createResource } from '@/shared/api';
import { contentLanguageKeys } from '@/shared/i18n';

/** `Language` — a row of the content-language registry (admin-api.md §11, super only). */
export const languageSchema = z.object({
  id: z.number(),
  code: z.string(),
  name: z.string(),
  english_name: z.string(),
  direction: z.string(),
  is_active: z.boolean(),
  is_default: z.boolean(),
  sort_order: z.number(),
});
export type Language = z.infer<typeof languageSchema>;

const optionsSchema = z.object({
  directions: z.array(z.string()),
  sources: z.array(z.object({ code: z.string(), name: z.string() })),
  default_code: z.string(),
  next_sort_order: z.number(),
});
export type LanguageOptions = z.infer<typeof optionsSchema>;

export const languagesApi = createResource({
  key: 'languages',
  path: '/languages',
  list: z.object({ items: z.array(languageSchema), default_code: z.string() }),
  detail: z.object({ language: languageSchema }),
  options: optionsSchema,
  // Every translatable form reads the public registry: adding or toggling a language changes them.
  alsoInvalidate: [contentLanguageKeys.all, ['language-translations']],
});

/** Store / regenerate answer: what was copied for the language. */
export const provisionSchema = z
  .object({
    source: z.string().optional(),
    provisioned: z
      .object({ messages: z.number(), lang_files: z.number(), smart_messages: z.number() })
      .partial()
      .optional(),
  })
  .passthrough();

// ── Translation editor: GET/PUT /languages/:id/translations ──
// scope "app" = the user app's UI strings; "server" = the texts the API itself answers with (errors, alerts, cards).

export type TranslationScope = 'app' | 'server';

export function translationScopeOf(value: string | null | undefined): TranslationScope {
  return value === 'server' ? 'server' : 'app';
}

const translationsSchema = z.object({
  language: languageSchema,
  scope: z.enum(['app', 'server']).catch('app'),
  namespaces: z.array(z.string()),
  namespace: z.string(),
  rows: z.array(z.object({ key: z.string(), value: z.string().nullable(), reference: z.string().nullable() })),
  default_code: z.string(),
  default_name: z.string(),
  is_default_locale: z.boolean(),
});
export type TranslationsPage = z.infer<typeof translationsSchema>;

export const translationKeys = {
  all: ['language-translations'] as const,
  page: (id: number, scope: TranslationScope, namespace: string) => [...translationKeys.all, id, scope, namespace] as const,
};

export function useTranslationsPage(id: number, scope: TranslationScope, namespace: string) {
  return useQuery({
    queryKey: translationKeys.page(id, scope, namespace),
    queryFn: ({ signal }) =>
      api.get(`/languages/${id}/translations`, { query: { scope, namespace }, schema: translationsSchema, signal }),
  });
}

export function useSaveTranslations(id: number) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (body: { scope: TranslationScope; namespace: string; rows: { key: string; value: string }[] }) =>
      api.put(`/languages/${id}/translations`, body, {
        schema: z.object({ namespace: z.string(), saved: z.number() }).passthrough(),
      }),
    onSuccess: (_data, body) => client.invalidateQueries({ queryKey: translationKeys.page(id, body.scope, body.namespace) }),
  });
}
