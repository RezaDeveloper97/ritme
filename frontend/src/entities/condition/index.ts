// Public API of the `condition` entity (CB-COND-02 on the CB-COND-01 / -06b API). Import only from here (CLAUDE.md §3.3).

export {
  CONDITION_CATALOG_GROUPS,
  CONDITION_NUDGE_KEYS,
  CONDITION_PROGRAMS,
  type ConditionCatalogGroup,
  type ConditionCatalogItem,
  type ConditionEnrolment,
  type ConditionNudge,
  type ConditionNudgeKey,
  type ConditionProgram,
  type ConditionsOverview,
} from './model/types';
export {
  CONDITION_LOOK,
  CONDITION_PATH,
  PROGRAMS_HUB_PATH,
  isConditionServiceTile,
  safeInAppPath,
} from './model/programs';
export { conditionKeys } from './api/keys';
export { conditionCatalogSchema, conditionNudgesSchema, conditionsOverviewSchema } from './api/schema';
export {
  fetchConditions,
  useConditionCatalog,
  useConditionNudges,
  useConditions,
  useEnrolCondition,
  useLeaveCondition,
} from './api/queries';

// CB-COND-05 — heavy-bleeding (PBAC) chart.
export {
  PBAC_CLOT_POINTS,
  PBAC_CLOTS,
  PBAC_FLOODING_POINTS,
  PBAC_LEVEL_POINTS,
  PBAC_LEVELS,
  PBAC_MAX_PADS,
  pbacScore,
  type PbacAlert,
  type PbacClots,
  type PbacDay,
  type PbacEntry,
  type PbacLevel,
  type PbacPeriod,
} from './model/pbac';
export { pbacDaySchema, pbacKeys, usePbacDay, useSavePbacDay } from './api/pbac';
// CB-COND-03: endometriosis pain diary.
export {
  PAIN_ANALGESIC_EFFECTS,
  PAIN_CATALOG_GROUPS,
  type PainAnalgesicEffect,
  type PainCatalogGroup,
  type PainDay,
  type PainDayInput,
} from './model/pain';
export { painDaySchema, painKeys, usePainCatalog, usePainDay, useSavePainDay } from './api/pain';
// CB-COND-04 PMDD daily questionnaire + cycle chart.
export {
  PMDD_MAX,
  PMDD_MIN,
  type PmddAlert,
  type PmddChart,
  type PmddChartDay,
  type PmddCycle,
  type PmddDay,
  type PmddItem,
  type PmddPattern,
  type PmddWindow,
} from './model/pmdd';
export {
  pmddChartSchema,
  pmddDaySchema,
  pmddItemsSchema,
  usePmddChart,
  usePmddDay,
  usePmddItems,
  useSavePmddDay,
} from './api/pmdd';

// CB-COND-07b — soft nudge card (hub + cycle home).
export { homeNudges } from './model/home-nudges';
export { ConditionNudgeCard } from './ui/ConditionNudgeCard';
export { HomeConditionNudge } from './ui/HomeConditionNudge';
// goose 00147 «تست PMS و PMDD» — the one-off screening test in front of the daily questionnaire.
export {
  PMS_RATINGS,
  PMS_SAFETY_ITEM,
  PMS_SCREEN_RESULTS,
  pmsNeedsSupport,
  pmsScreenResult,
  type PmsAnswers,
  type PmsRating,
  type PmsScreenItem,
  type PmsScreenKind,
  type PmsScreenResult,
} from './model/pms-screen';
export { PMS_SCREEN_GROUP, pmsScreenItemsSchema, usePmsScreenItems } from './api/pms-screen';
