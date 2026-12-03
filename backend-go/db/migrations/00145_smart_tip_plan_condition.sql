-- 00145_smart_tip_plan_condition.sql — the paid smart tips read the plan, not the legacy is_premium (BE02-2).
-- tip.corr.luteal_energy_drop / tip.corr.hormone_skin (goose 00133) and tip.preg.corr.pregnancy_mood (goose 00135)
-- were seeded with `is_premium eq true`, which is user_profiles.subscription_type = 'premium': a field the user can
-- write through PUT /profile and that a Plus purchase never sets. So a Plus/trial user never got these tips and a free
-- user who sent subscription_type=premium did. They now read the plan fact (`plan in [plus, trial]`), like
-- internal/messages/cycletips. Only the seeded condition is replaced, so any other admin edit of the rule stays.
-- Data only; the tip.* rules exist only in the Go schema (00133/00135 have no Laravel twin), so this has none either.

-- +goose Up
UPDATE `message_rules`
SET `conditions` = REPLACE(`conditions`, '{"fact":"is_premium","op":"eq","value":true}',
  '{"fact":"plan","op":"in","value":["plus","trial"]}')
WHERE `rule_key` IN ('tip.corr.luteal_energy_drop', 'tip.corr.hormone_skin', 'tip.preg.corr.pregnancy_mood');

-- +goose Down
UPDATE `message_rules`
SET `conditions` = REPLACE(`conditions`, '{"fact":"plan","op":"in","value":["plus","trial"]}',
  '{"fact":"is_premium","op":"eq","value":true}')
WHERE `rule_key` IN ('tip.corr.luteal_energy_drop', 'tip.corr.hormone_skin', 'tip.preg.corr.pregnancy_mood');
