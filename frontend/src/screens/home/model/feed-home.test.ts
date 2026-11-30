import { describe, expect, it } from 'vitest';

import { ALL_MODULES_ON } from '@/entities/app-module';
import { feedLinkTarget, feedState, parseFeed, type FeedItem } from '@/entities/message';

import { bannerSource, feedItemKey, firstVisible, usableLink } from './feed-home';

const item = (over: Partial<FeedItem> = {}): FeedItem => ({
  slot: 'status_banner',
  id: 3,
  alertId: null,
  ruleKey: 'banner.overdue',
  version: 1,
  variant: 'a',
  kind: 'engine',
  level: 'info',
  title: 't',
  body: 'b',
  ctaText: null,
  ctaDeeplink: null,
  dismissible: true,
  evidence: null,
  ...over,
});

describe('banner source precedence', () => {
  it('feed copy wins over the built-in banner', () => {
    expect(bannerSource(item(), true)).toBe('feed');
    expect(bannerSource(item(), false)).toBe('feed');
  });
  it('falls back to the built-in copy, then to nothing', () => {
    expect(bannerSource(null, true)).toBe('built-in');
    expect(bannerSource(null, false)).toBe('none');
  });
});

describe('feed state', () => {
  it('feed 404 (parsed to null and settled) or offline → legacy: the home shows its built-in copy', () => {
    expect(feedState({ data: null, isPending: false, fetchStatus: 'idle' })).toBe('legacy');
    expect(feedState({ data: undefined, isPending: false, fetchStatus: 'idle' })).toBe('legacy');
  });
  it('in flight → loading; answered → ready', () => {
    expect(feedState({ data: undefined, isPending: true, fetchStatus: 'fetching' })).toBe('loading');
    const feed = parseFeed({ slots: {}, alerts: { open: 0, urgent: 0 }, rules_rev: 1 });
    expect(feedState({ data: feed, isPending: false, fetchStatus: 'idle' })).toBe('ready');
  });
});

describe('dismissal and links', () => {
  it('a dismissed item is skipped for the session', () => {
    const a = item({ id: 1 });
    const b = item({ id: 2 });
    expect(firstVisible([a, b], new Set([feedItemKey(a)]))).toBe(b);
    expect(firstVisible([a], new Set([feedItemKey(a)]))).toBeNull();
  });
  it('hides a route CTA whose module is off, keeps in-page actions', () => {
    const route = feedLinkTarget('ritme://todo');
    expect(usableLink(route, ALL_MODULES_ON)).toEqual({ kind: 'route', path: '/todo' });
    expect(usableLink(route, { ...ALL_MODULES_ON, todo: false })).toBeNull();
    const act = feedLinkTarget('ritme://period/end');
    expect(usableLink(act, { ...ALL_MODULES_ON, todo: false })).toEqual({ kind: 'action', action: 'edit_end' });
  });
});
