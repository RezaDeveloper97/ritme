-- 00134_retire_message_groups.sql — remove the message_contents rows of the groups whose messages moved into the
-- message engine (D-216, user request 2026-11-29: no dead rows left behind). Data only, no schema change, no
-- Laravel twin.
--
-- The cycle home's smart tip is the tip.* rules (goose 00133), the menopause home cards read meno.* and the
-- condition nudges cond.* (their rule content, the same copy the alerts inbox shows). Nothing lists, creates or
-- edits these groups any more (registry.Retired). GET /messages/daily still answers the cycle bundle for the
-- phase-card fallback: without rows it reads the code defaults, as it does for any language without a row.
-- Down restores nothing: the rows were seed copies of the code defaults (plus admin edits the rules replaced).
-- +goose Up
DELETE FROM `message_contents` WHERE `group` IN (
  'cycle_base_non_ttc', 'cycle_base_ttc', 'cycle_override', 'correlation_cycle', 'pattern',
  'nutrition_cycle', 'nutrition_ttc', 'nutrition_symptom', 'sleep_cycle', 'sleep_symptom',
  'exercise_cycle', 'exercise_symptom', 'exercise_ttc',
  'menopause_message', 'condition_nudge');

-- +goose Down
SELECT 1;
