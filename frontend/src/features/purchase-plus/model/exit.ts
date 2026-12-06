'use client';

import { useEffect, useState } from 'react';

import { endFlow, flowOrigin } from '@/shared/back-stack';
import { useRouter } from '@/shared/i18n';

/**
 * The ways out of the Plus flow (paywall → plans → checkout → gateway →
 * success; also the credit packs), back to the screen it was entered from —
 * the assistant chat that said «اشتراک لازم است», the locked analysis card —
 * instead of a fixed screen (frontend/CLAUDE.md §4.2, `shared/back-stack/flow-origin`).
 *
 * - `close()` — the paywall's ×: the user gives up; back to that screen.
 * - `finish()` — «ادامه» after a purchase or a trial: back to that screen, the
 *   flow's steps popped from history where they are still behind.
 * - `hasOrigin` — known after mount (sessionStorage); picks the CTA's label.
 */
export function usePlusFlowExit(fallback: { close: string; finish: string }) {
  const router = useRouter();
  const [hasOrigin, setHasOrigin] = useState(false);

  useEffect(() => setHasOrigin(flowOrigin('plus') !== null), []);

  const leave = (whenUnknown: () => void) => {
    const origin = flowOrigin('plus');
    endFlow('plus');
    if (origin) router.backTo(origin);
    else whenUnknown();
  };

  return {
    hasOrigin,
    close: () => leave(() => router.back(fallback.close)),
    finish: () => leave(() => router.replace(fallback.finish)),
  };
}
