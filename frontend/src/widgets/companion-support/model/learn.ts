import type { IconName } from '@/shared/ui';

/*
 * «یادگیری» (companion v2, compLearn): four short, non-medical topics with static copy under
 * `companionHome.learn.topics.<id>`. Since the companion blog (`GET /companion/articles`) they are the home tiles and
 * the learn page's fallback while no companion article is published.
 */

export type LearnTopicId = 'cycle' | 'support' | 'space' | 'empathy';

export interface LearnTopic {
  id: LearnTopicId;
  icon: IconName;
  /** Tint accent of the tile (`cmh2-tile is-<accent>`). */
  accent: 'brand' | 'bloom' | 'data' | 'warm';
}

export const LEARN_TOPICS: readonly LearnTopic[] = [
  { id: 'cycle', icon: 'book', accent: 'brand' },
  { id: 'support', icon: 'heart', accent: 'bloom' },
  { id: 'space', icon: 'smile', accent: 'data' },
  { id: 'empathy', icon: 'chat', accent: 'warm' },
];

export function learnTopic(id: LearnTopicId): LearnTopic {
  return LEARN_TOPICS.find((t) => t.id === id)!;
}

/**
 * Index of today's tip in a list of `count`, from an ISO day (`YYYY-MM-DD`): days since the epoch, so the
 * tip turns over once a day and walks the whole list.
 */
export function dailyIndex(isoDay: string, count: number): number {
  if (count <= 0) return 0;
  const [y, m, d] = isoDay.split('-').map(Number);
  if (!y || !m || !d) return 0;
  const days = Math.floor(Date.UTC(y, m - 1, d) / 86_400_000);
  return ((days % count) + count) % count;
}
