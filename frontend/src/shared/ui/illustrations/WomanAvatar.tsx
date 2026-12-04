import clsx from 'clsx';
import type { ReactNode } from 'react';

import { type IllustrationProps, svgA11y } from './svg-a11y';
import '@/shared/ui/styles/wav.css';

/**
 * The avatar set users pick from while profile photos are off: flat, playful
 * woman busts on a tinted disc, drawn to fill a round frame (the caller's
 * container clips it). Every fill is a `.wav-c-*` class on a token, so the set
 * flips with the theme. The codes are stable — they are stored on the device
 * and used as autopilot option codes; add new ones at the end, never rename.
 */
export const WOMAN_AVATARS = ['classic', 'hijab', 'bun', 'curly', 'bob', 'ponytail', 'pigtails', 'headphones'] as const;
export type WomanAvatarKind = (typeof WOMAN_AVATARS)[number];
export const DEFAULT_WOMAN_AVATAR: WomanAvatarKind = 'classic';

export function isWomanAvatarKind(value: unknown): value is WomanAvatarKind {
  return typeof value === 'string' && (WOMAN_AVATARS as readonly string[]).includes(value);
}

type Tone =
  | 'skin' | 'skin2' | 'skin3'
  | 'hair' | 'hair2' | 'hair3'
  | 'bloom' | 'brand' | 'data' | 'warm' | 'success';

type Eyes = 'dots' | 'happy' | 'wink' | 'sleepy';
type Mouth = 'smile' | 'grin';

const c = (tone: Tone) => `wav-c-${tone}`;

/** Neck, face, cheeks, eyes and mouth — the part every avatar shares. */
function Face({ skin, eyes, mouth = 'smile', cy = 45 }: { skin: Tone; eyes: Eyes; mouth?: Mouth; cy?: number }) {
  const ey = cy + 1.5;
  const eye = (x: number, kind: Eyes) => {
    if (kind === 'dots') return <circle key={x} className="wav-ink" cx={x} cy={ey} r="1.8" />;
    const d =
      kind === 'happy'
        ? `M${x - 2.6} ${ey + 0.8}Q${x} ${ey - 2.4} ${x + 2.6} ${ey + 0.8}`
        : `M${x - 2.6} ${ey - 0.6}Q${x} ${ey + 2.2} ${x + 2.6} ${ey - 0.6}`;
    return <path key={x} className="wav-line" d={d} />;
  };
  const my = cy + 10.5;
  return (
    <>
      <rect className={c(skin)} x="43" y={cy + 11} width="14" height="20" rx="6" />
      <ellipse className={c(skin)} cx="50" cy={cy} rx="17" ry="19" />
      <circle className="wav-cheek" cx="40" cy={cy + 7} r="3.2" />
      <circle className="wav-cheek" cx="60" cy={cy + 7} r="3.2" />
      {eyes === 'wink' ? [eye(43, 'dots'), eye(57, 'happy')] : [eye(43, eyes), eye(57, eyes)]}
      {mouth === 'grin' ? (
        <path className="wav-mouth" d={`M45 ${my - 1}Q50 ${my + 6} 55 ${my - 1}Z`} />
      ) : (
        <path className="wav-line" d={`M46 ${my}Q50 ${my + 3} 54 ${my}`} />
      )}
    </>
  );
}

/** Shoulders in a top colour. */
const Top = ({ tone }: { tone: Tone }) => <path className={c(tone)} d="M14 104C14 84 30 74 50 74C70 74 86 84 86 104Z" />;

const Bg = ({ tone }: { tone: Tone }) => <rect className={`wav-bg-${tone}`} width="100" height="100" />;

const DRAWINGS: Record<WomanAvatarKind, () => ReactNode> = {
  classic: () => (
    <>
      <Bg tone="bloom" />
      <path className={c('hair')} d="M50 14C30 14 22 30 23 48C24 62 20 74 17 84L83 84C80 74 76 62 77 48C78 30 70 14 50 14Z" />
      <Top tone="bloom" />
      <Face skin="skin" eyes="dots" />
      <path className={c('hair')} d="M32 46C31 29 40 21 51 21C62 21 70 29 68 44C60 41 53 35 50 28C47 37 40 43 32 46Z" />
    </>
  ),
  hijab: () => (
    <>
      <Bg tone="brand" />
      <Top tone="data" />
      <path className={c('brand')} d="M50 17C30 17 23 33 24 50C25 64 28 72 24 84L76 84C72 72 75 64 76 50C77 33 70 17 50 17Z" />
      <Face skin="skin2" eyes="happy" cy={47} />
      <path className="wav-scarf-band" d="M33 44C33 30 41 25 50 25C59 25 67 30 67 44C61 37 56 34 50 34C44 34 39 37 33 44Z" />
      <path className={c('brand')} d="M35 61C40 69 60 69 65 61L72 76C63 84 37 84 28 76Z" />
    </>
  ),
  bun: () => (
    <>
      <Bg tone="data" />
      <ellipse className={c('hair2')} cx="50" cy="40" rx="20" ry="19" />
      <circle className={c('hair2')} cx="50" cy="17" r="9" />
      <Top tone="warm" />
      <Face skin="skin" eyes="dots" />
      <path className={c('hair2')} d="M32 44C31 30 40 23 51 23C62 23 69 30 68 40C58 38 46 34 40 30C38 36 35 41 32 44Z" />
      <circle className="wav-glass" cx="43" cy="46.5" r="5.6" />
      <circle className="wav-glass" cx="57" cy="46.5" r="5.6" />
      <path className="wav-line" d="M48.6 46.5H51.4" />
    </>
  ),
  curly: () => (
    <>
      <Bg tone="warm" />
      <ellipse className={c('hair')} cx="50" cy="42" rx="23" ry="21" />
      {[[30, 31], [38, 21], [50, 17], [62, 21], [70, 31], [74, 44], [26, 44], [27, 56], [73, 56], [30, 66], [70, 66]].map(([x, y]) => (
        <circle key={`${x}-${y}`} className={c('hair')} cx={x} cy={y} r="8.5" />
      ))}
      <Top tone="success" />
      <Face skin="skin3" eyes="happy" mouth="grin" cy={47} />
      {[[39, 29], [50, 27], [61, 29]].map(([x, y]) => (
        <circle key={`f-${x}`} className={c('hair')} cx={x} cy={y} r="6.5" />
      ))}
    </>
  ),
  bob: () => (
    <>
      <Bg tone="success" />
      <path className={c('hair3')} d="M50 20C32 20 25 32 26 48C26 56 27 62 30 65L70 65C73 62 74 56 74 48C75 32 68 20 50 20Z" />
      <Top tone="brand" />
      <Face skin="skin2" eyes="wink" />
      <path className={c('hair3')} d="M33 41C32 27 40 21 50 21C60 21 68 27 67 41Q50 35 33 41Z" />
    </>
  ),
  ponytail: () => (
    <>
      <Bg tone="bloom" />
      <path className={c('hair2')} d="M63 25C81 25 88 43 81 60C78 68 72 72 69 69C76 56 74 40 63 34Z" />
      <ellipse className={c('hair2')} cx="50" cy="40" rx="19" ry="19" />
      <Top tone="data" />
      <Face skin="skin" eyes="happy" mouth="grin" />
      <path className={c('hair2')} d="M32 45C31 29 40 22 51 22C62 22 70 29 68 42C59 40 50 35 45 28C42 36 37 42 32 45Z" />
      <path className="wav-bow" d="M65 24L57 18V30Z" />
      <path className="wav-bow" d="M65 24L73 18V30Z" />
      <circle className="wav-bow-knot" cx="65" cy="24" r="2.6" />
    </>
  ),
  pigtails: () => (
    <>
      <Bg tone="warm" />
      <ellipse className={c('hair')} cx="25" cy="54" rx="7.5" ry="13" />
      <ellipse className={c('hair')} cx="75" cy="54" rx="7.5" ry="13" />
      <circle className={c('bloom')} cx="29" cy="41" r="3.4" />
      <circle className={c('bloom')} cx="71" cy="41" r="3.4" />
      <ellipse className={c('hair')} cx="50" cy="40" rx="19" ry="19" />
      <Top tone="bloom" />
      <Face skin="skin3" eyes="dots" mouth="grin" />
      <path className={c('hair')} d="M32 44C31 29 40 22 50 22C60 22 69 29 68 44C62 40 54 34 50 28C46 34 38 40 32 44Z" />
      {[[37.5, 50.5], [40, 53], [36, 53.5], [62.5, 50.5], [60, 53], [64, 53.5]].map(([x, y]) => (
        <circle key={`${x}-${y}`} className="wav-freckle" cx={x} cy={y} r="0.9" />
      ))}
    </>
  ),
  headphones: () => (
    <>
      <Bg tone="brand" />
      <path className={c('hair3')} d="M50 15C31 15 23 30 24 47C25 60 21 73 19 84L81 84C79 73 75 60 76 47C77 30 69 15 50 15Z" />
      <Top tone="warm" />
      <Face skin="skin2" eyes="sleepy" />
      <path className={c('hair3')} d="M33 45C32 29 41 22 52 22C62 22 69 30 67 42C57 39 47 33 44 27C42 35 38 41 33 45Z" />
      <path className="wav-band" d="M29 45C29 19 71 19 71 45" />
      <rect className={c('brand')} x="23" y="39" width="10" height="15" rx="4.5" />
      <rect className={c('brand')} x="67" y="39" width="10" height="15" rx="4.5" />
    </>
  ),
};

interface WomanAvatarProps extends Omit<IllustrationProps, 'onHero'> {
  kind?: WomanAvatarKind;
}

export function WomanAvatar({ kind = DEFAULT_WOMAN_AVATAR, size = 96, label, className }: WomanAvatarProps) {
  const Drawing = DRAWINGS[kind] ?? DRAWINGS[DEFAULT_WOMAN_AVATAR];
  return (
    <svg width={size} height={size} viewBox="0 0 100 100" className={clsx('wav', className)} {...svgA11y(label)}>
      <Drawing />
    </svg>
  );
}
