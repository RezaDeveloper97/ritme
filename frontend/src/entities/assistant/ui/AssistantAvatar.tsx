import { clsx } from 'clsx';

import { IconCircle } from '@/shared/ui';

import type { Department } from '../api/schema';
import { deptIcon } from '../model/format';
import { deptAvatar } from '../model/persona';
import '@/shared/ui/styles/as.css';

type Size = 'sm' | 'md' | 'lg';
const ICON_SIZE = { sm: 'sm', md: 'md', lg: 'lg' } as const;

/** The character's portrait (decorative: her name is always written next to it), or the department icon. */
export function AssistantAvatar({ dept, size = 'md', className }: { dept: Pick<Department, 'code' | 'icon'>; size?: Size; className?: string }) {
  const src = deptAvatar(dept.code);
  if (!src) return <IconCircle icon={deptIcon(dept.icon)} tone="brand" size={ICON_SIZE[size]} className={className} />;
  // eslint-disable-next-line @next/next/no-img-element -- a small static WebP (200 px), already optimised
  return <img src={src} alt="" aria-hidden className={clsx('as-avatar', `is-${size}`, className)} draggable={false} />;
}
