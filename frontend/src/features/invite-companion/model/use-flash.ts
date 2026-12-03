'use client';

import { useEffect, useRef, useState } from 'react';

export type ShareFeedback = 'copied' | 'shared' | 'failed';

/** The copy/share confirmation of the invite code: shown for 2.5 s, the timer cleared on unmount. */
export function useFlash(): [ShareFeedback | null, (value: ShareFeedback) => void] {
  const [feedback, setFeedback] = useState<ShareFeedback | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => {
    if (timer.current) clearTimeout(timer.current);
  }, []);

  const flash = (value: ShareFeedback) => {
    setFeedback(value);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => setFeedback(null), 2500);
  };

  return [feedback, flash];
}
