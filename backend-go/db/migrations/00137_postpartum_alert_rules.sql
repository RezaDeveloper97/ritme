-- 00137_postpartum_alert_rules.sql — the postpartum alerts as message rules (D-216 follow-up, route 2: one decision
-- layer for every message). Data only (no schema change), so no Laravel twin: Laravel never serves the inbox.
--
-- One approved alerts_inbox rule per alert of the postpartum screens: rule_key pp.<alert>. The red flags (fever,
-- pad_per_hour, severe_pain, breathless) are safety follow_soon rules with the 115 call (content.contact_phone),
-- locked; the lochia warnings (heavy_bleeding, large_clots) clinical worth_followup, locked; the mood check-in prompts
-- (checkin_short, checkin_full) product suggestions, once a day. The conditions read the pp.* facts (the recovery
-- log's flags and the check-in due, computed as before by the postpartum module). Generated from
-- internal/messages/ppmessages (Defs + copy/<code>.json: go test ./internal/messages/ppmessages -run TestSeedSQL
-- -seed-out=…; fa base, content.translations.en) and pinned by the migration int test. ON DUPLICATE KEY keeps rules
-- already seeded (or edited).
--
-- An admin's postpartum_alert row of these alerts (title / body / action) is carried onto the rule — the default
-- language's onto the base text, another language's onto its translation — and then removed with the rest of those
-- rows: nothing reads them any more (call_when and visit_due stay, they are page copy).
-- Down removes the inbox rows of these rules, then the rules; the deleted copy rows are not restored.
-- +goose Up
-- +goose StatementBegin
INSERT INTO `message_rules` (rule_key, title, level, kind, priority, placement, content, conditions, exceptions,
  variants_enabled, ab_split, cap_count, cap_period, cooldown_days, audience_percent, status, is_active, version,
  approved_version, locked, created_at, updated_at)
VALUES
('pp.fever', 'Postpartum: fever', 'follow_soon', 'safety', 1000, 'alerts_inbox', '{"a":{"title":"تبت بالاست","body":"تب بعد از زایمان می‌تواند نشانهٔ عفونت باشد و نباید منتظر بمانی. همین حالا با ۱۱۵ تماس بگیر یا به اورژانس برو."},"seen":"امروز دمای بدنت را در حد تب ثبت کردی.","confidence":"این از ثبت خودت است، نه تشخیص؛ تب بعد از زایمان باید همان روز بررسی شود.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"Your temperature is high","body":"A fever after birth can be a sign of infection, so don’t wait. Call 115 now or go to the emergency department."},"seen":"Today you logged a temperature in the fever range.","confidence":"This comes from your own log, not a diagnosis; a fever after birth should be checked the same day.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"fever"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.pad_per_hour', 'Postpartum: a pad soaked within an hour', 'follow_soon', 'safety', 1000, 'alerts_inbox', '{"a":{"title":"یک پد در کمتر از یک ساعت خیس شد","body":"این خون‌ریزی زیاد است و باید فوری بررسی شود. همین حالا با ۱۱۵ تماس بگیر یا به اورژانس برو."},"seen":"امروز ثبت کردی که یک پد در کمتر از یک ساعت خیس شده.","confidence":"این از ثبت خودت است، نه تشخیص؛ خون‌ریزی به این اندازه باید فوری بررسی شود.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"A pad soaked in under an hour","body":"This is heavy bleeding and needs to be checked straight away. Call 115 now or go to the emergency department."},"seen":"Today you logged a pad soaked in under an hour.","confidence":"This comes from your own log, not a diagnosis; bleeding this heavy needs to be checked straight away.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"pad_per_hour"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.severe_pain', 'Postpartum: severe pain', 'follow_soon', 'safety', 1000, 'alerts_inbox', '{"a":{"title":"درد شدید داری","body":"درد شدید شکم، قفسهٔ سینه، سر یا ساق پا بعد از زایمان را جدی بگیر. همین حالا با ۱۱۵ تماس بگیر یا به اورژانس برو."},"seen":"امروز درد شدید ثبت کردی.","confidence":"این از ثبت خودت است، نه تشخیص؛ درد شدید بعد از زایمان باید فوری بررسی شود.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"You have severe pain","body":"Take severe pain in your belly, chest, head or calf after birth seriously. Call 115 now or go to the emergency department."},"seen":"Today you logged severe pain.","confidence":"This comes from your own log, not a diagnosis; severe pain after birth needs to be checked straight away.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"severe_pain"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.breathless', 'Postpartum: short of breath', 'follow_soon', 'safety', 1000, 'alerts_inbox', '{"a":{"title":"نفست تنگ است","body":"تنگی نفس بعد از زایمان باید فوری بررسی شود، حتی اگر کم باشد. همین حالا با ۱۱۵ تماس بگیر یا به اورژانس برو."},"seen":"امروز تنگی نفس ثبت کردی.","confidence":"این از ثبت خودت است، نه تشخیص؛ تنگی نفس بعد از زایمان باید فوری بررسی شود.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"You are short of breath","body":"Shortness of breath after birth needs to be checked straight away, even if it is mild. Call 115 now or go to the emergency department."},"seen":"Today you logged shortness of breath.","confidence":"This comes from your own log, not a diagnosis; shortness of breath after birth needs to be checked straight away.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"breathless"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.heavy_bleeding', 'Postpartum: heavy bleeding logged', 'worth_followup', 'clinical', 700, 'alerts_inbox', '{"a":{"title":"خون‌ریزی زیاد ثبت کردی","body":"اگر در یک ساعت یک پد کامل خیس می‌شود یا خون‌ریزی ناگهان بیشتر شده، همین حالا با پزشک تماس بگیر یا با ۱۱۵ تماس بگیر."},"seen":"امروز مقدار خون‌ریزی پس از زایمان را «زیاد» ثبت کردی.","confidence":"این از ثبت خودت است، نه تشخیص؛ پزشک یا ماما می‌تواند بگوید طبیعی است یا نه.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"You logged heavy bleeding","body":"If you soak a full pad in an hour or the bleeding suddenly gets heavier, call your doctor or 115 now."},"seen":"Today you logged your postpartum bleeding as heavy.","confidence":"This comes from your own log, not a diagnosis; your doctor or midwife can tell whether it is expected.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"heavy_bleeding"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.large_clots', 'Postpartum: large clots logged', 'worth_followup', 'clinical', 690, 'alerts_inbox', '{"a":{"title":"لخته بزرگ ثبت کردی","body":"دفع لخته‌های بزرگ (بزرگ‌تر از یک گردو) بعد از روزهای اول را با پزشک در میان بگذار. اگر با خون‌ریزی زیاد یا سرگیجه همراه است، همین حالا تماس بگیر."},"seen":"امروز دفع لختهٔ بزرگ ثبت کردی.","confidence":"این از ثبت خودت است، نه تشخیص؛ پزشک یا ماما می‌تواند بگوید طبیعی است یا نه.","contact":"تماس با ۱۱۵","contact_phone":"115","translations":{"en":{"a":{"title":"You logged large clots","body":"Tell your doctor about large clots (bigger than a walnut) after the first days. If they come with heavy bleeding or dizziness, call now."},"seen":"Today you logged passing large clots.","confidence":"This comes from your own log, not a diagnosis; your doctor or midwife can tell whether it is expected.","contact":"Call 115"}}}', '[{"op":"and","items":[{"fact":"pp.recovery_flags","op":"contains","value":"large_clots"}]}]', '[]', 0, 50, NULL, NULL, 0, 100, 'approved', 1, 1, 1, 1, NOW(), NOW()),
('pp.checkin_short', 'Postpartum: weekly mood check-in due', 'suggestion', 'product', 60, 'alerts_inbox', '{"a":{"title":"چک‌این هفتگی حال روحی","body":"سه سؤال کوتاه؛ کمتر از یک دقیقه وقت می‌گیرد.","cta_label":"شروع","cta_target":"/postpartum/mood"},"translations":{"en":{"a":{"title":"Weekly mood check-in","body":"Three short questions; it takes less than a minute.","cta_label":"Start","cta_target":"/postpartum/mood"}}}}', '[{"op":"and","items":[{"fact":"pp.checkin_due","op":"eq","value":"short"}]}]', '[]', 0, 50, 1, 'day', 0, 100, 'approved', 1, 1, 1, 0, NOW(), NOW()),
('pp.checkin_full', 'Postpartum: full mood check-in due', 'suggestion', 'product', 50, 'alerts_inbox', '{"a":{"title":"چک‌این کامل حال روحی","body":"۱۰ سؤال کوتاه، هر دو هفته یک بار، تا روند حالت را ببینی.","cta_label":"شروع","cta_target":"/postpartum/mood"},"translations":{"en":{"a":{"title":"Full mood check-in","body":"10 short questions every two weeks, so you can see how you are doing over time.","cta_label":"Start","cta_target":"/postpartum/mood"}}}}', '[{"op":"and","items":[{"fact":"pp.checkin_due","op":"eq","value":"full"}]}]', '[]', 0, 50, 1, 'day', 0, 100, 'approved', 1, 1, 1, 0, NOW(), NOW())
ON DUPLICATE KEY UPDATE `id` = `id`;
-- +goose StatementEnd

-- An admin's texts (a non-empty field wins over the seed). Title and body of the default language go to content.a,
-- of another language to content.translations.<code>.a (when the rule carries that language); the action label is
-- the check-in's button (cta_label) or the alert's call text (contact).
UPDATE `message_rules` r
  JOIN `message_contents` m ON m.`group` = 'postpartum_alert' AND r.`rule_key` = CONCAT('pp.', m.`item_key`)
  JOIN `languages` l ON l.`code` = m.`locale` AND l.`is_default` = 1
   SET r.`content` = JSON_SET(r.`content`,
         '$.a.title', COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.title')), ''), JSON_VALUE(r.`content`, '$.a.title')),
         '$.a.body', COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.body')), ''), JSON_VALUE(r.`content`, '$.a.body')))
 WHERE r.`rule_key` LIKE 'pp.%';
UPDATE `message_rules` r
  JOIN `message_contents` m ON m.`group` = 'postpartum_alert' AND r.`rule_key` = CONCAT('pp.', m.`item_key`)
  JOIN `languages` l ON l.`code` = m.`locale` AND l.`is_default` = 1
   SET r.`content` = JSON_SET(r.`content`, '$.a.cta_label',
         COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.action')), ''), JSON_VALUE(r.`content`, '$.a.cta_label')))
 WHERE r.`rule_key` IN ('pp.checkin_short', 'pp.checkin_full');
UPDATE `message_rules` r
  JOIN `message_contents` m ON m.`group` = 'postpartum_alert' AND r.`rule_key` = CONCAT('pp.', m.`item_key`)
  JOIN `languages` l ON l.`code` = m.`locale` AND l.`is_default` = 1
   SET r.`content` = JSON_SET(r.`content`, '$.contact',
         COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.action')), ''), JSON_VALUE(r.`content`, '$.contact')))
 WHERE r.`rule_key` LIKE 'pp.%' AND r.`rule_key` NOT IN ('pp.checkin_short', 'pp.checkin_full');
UPDATE `message_rules` r
  JOIN `message_contents` m ON m.`group` = 'postpartum_alert' AND r.`rule_key` = CONCAT('pp.', m.`item_key`)
  JOIN `languages` l ON l.`code` = m.`locale` AND l.`is_default` = 0
   SET r.`content` = JSON_SET(r.`content`,
         CONCAT('$.translations.', m.`locale`, '.a.title'),
         COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.title')), ''), JSON_VALUE(r.`content`, CONCAT('$.translations.', m.`locale`, '.a.title'))),
         CONCAT('$.translations.', m.`locale`, '.a.body'),
         COALESCE(NULLIF(TRIM(JSON_VALUE(m.`payload`, '$.body')), ''), JSON_VALUE(r.`content`, CONCAT('$.translations.', m.`locale`, '.a.body'))))
 WHERE r.`rule_key` LIKE 'pp.%' AND JSON_CONTAINS_PATH(r.`content`, 'one', CONCAT('$.translations.', m.`locale`, '.a'));

DELETE FROM `message_contents` WHERE `group` = 'postpartum_alert' AND `item_key` IN (
  'fever', 'pad_per_hour', 'severe_pain', 'breathless', 'heavy_bleeding', 'large_clots', 'checkin_short', 'checkin_full');

-- +goose Down
DELETE i FROM `message_inbox` i JOIN `message_rules` r ON r.`id` = i.`rule_id` WHERE r.`rule_key` LIKE 'pp.%';
DELETE FROM `message_rules` WHERE `rule_key` LIKE 'pp.%';
