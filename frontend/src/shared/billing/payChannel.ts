'use client';

import { useEffect, useState } from 'react';

import { nativePayChannel } from '../pwa/notify/device';

/**
 * The payment channel of this runtime: the store a build of the Android app was
 * installed from (`bazaar`, …), or null for the web app and a direct download.
 * It rides on every checkout and the API maps it to that store's payment
 * service (PAYMENT_CHANNELS); without one the default gateway is used. Unlike
 * the billing channel (`getBillingChannel`, the WebView shell's in-app billing
 * bridge), the flow stays the web one — only the gateway differs.
 */
export function getPaymentChannel(): string | null {
  return nativePayChannel();
}

/** `getPaymentChannel` for rendering: null on the server and during hydration. */
export function usePaymentChannel(): string | null {
  const [channel, setChannel] = useState<string | null>(null);
  useEffect(() => {
    setChannel(getPaymentChannel());
  }, []);
  return channel;
}
