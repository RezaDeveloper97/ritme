-- 00138_ttc_lh_tip_rule.sql — the TTC home's «take an LH test today» as a message rule (D-216, route 2: one decision
-- layer for every message). Data only (no schema change), so no Laravel twin.
--
-- tip.ttc.lh_test (smart_tip, clinical, topic fertile_window): trying to conceive, in the fertile window, and no LH
-- result logged today (the new lh_logged_today fact: the log sheet's measurements.lh_test or the /fertility LH log).
-- The home used to decide this card by itself (LhTipCard); its copy was the app's fertility.home.lhTip strings.
-- Generated from internal/messages/cycletips (TTCDefs: go test ./internal/messages/cycletips -run TestSeedSQL
-- -seed-set=ttc -seed-out=…) and pinned by the migration int test. ON DUPLICATE KEY keeps a rule already seeded.
-- Down removes the rule.
-- +goose Up
-- +goose StatementBegin
INSERT INTO `message_rules` (rule_key, title, level, kind, priority, placement, content, conditions, exceptions, topics,
  variants_enabled, ab_split, cap_count, cap_period, cooldown_days, audience_percent, status, is_active, version,
  approved_version, locked, created_at, updated_at)
VALUES
('tip.ttc.lh_test', 'TTC smart tip: take an LH test today', 'info', 'clinical', 790, 'smart_tip', '{"a":{"title":"امروز تست LH بزن","body":"بین ساعت ۱۰ صبح تا ۸ شب، وقتی چند ساعت ادرار نکرده‌ای. تست مثبت یعنی تخمک‌گذاری در ۲۴ تا ۳۶ ساعت آینده."},"translations":{"en":{"a":{"title":"Take an LH test today","body":"Between 10 am and 8 pm, after a few hours without urinating. A positive result means ovulation within the next 24–36 hours."}}}}', '[{"op":"and","items":[{"fact":"mode","op":"eq","value":"ttc"},{"fact":"main_phase","op":"eq","value":"fertile"},{"fact":"lh_logged_today","op":"eq","value":false}]}]', '[]', '["fertile_window"]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 0, NOW(), NOW())
ON DUPLICATE KEY UPDATE `id` = `id`;
-- +goose StatementEnd

-- +goose Down
DELETE FROM `message_rules` WHERE `rule_key` = 'tip.ttc.lh_test';
