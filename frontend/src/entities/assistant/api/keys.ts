/** Query keys of the assistant (CLAUDE.md §8). */
export const assistantKeys = {
  all: ['assistant'] as const,
  hub: () => [...assistantKeys.all, 'hub'] as const,
  department: (code: string) => [...assistantKeys.all, 'department', code] as const,
  profile: () => [...assistantKeys.all, 'profile'] as const,
  conversations: () => [...assistantKeys.all, 'conversations'] as const,
  conversation: (id: number) => [...assistantKeys.all, 'conversation', id] as const,
  /** Same shape as every per-feature consent (`['consents', code]`), under the privacy list's `['consents']` root. */
  consent: (code: string) => ['consents', code] as const,
};
