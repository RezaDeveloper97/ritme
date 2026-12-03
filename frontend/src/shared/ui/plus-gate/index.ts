// Plus gating primitives (B-N2-08). Pure UI — no entity imports; data comes in via props.
// Screens wire it themselves (copy from `plus.gate`, lock state from `@/entities/plus`'s `usePlusLocked`).
export {
  PLUS_QUOTA_EXCEEDED,
  PLUS_REQUIRED,
  plusDenialOf,
  upgradeHelps,
  type PlusDenial,
  type PlusDenialKind,
} from './denial';
export { PlusBadge, PlusGate } from './PlusGate';
