-- 00147_assistant_personas.sql — the assistant clinic gets a simpler shape (user request 2026-12-04): every department
-- is a named character with her own avatar and voice, and the general-medicine department merges into gynecology.
--
--   general       is_active = 0; its conversations move to gynecology so the history stays in one place.
--   gynecology    «نیلا» — women's and general health: its prompt also covers everyday symptoms, medicines and lab
--                 values, its guardrails also carry the medicine rules of general; first in the list.
--   others        «رها» (sexual health), «یاس» (skin & beauty), «پونه» (nutrition), «آرام» (mental health).
--   every row     name = the character's name, tagline = her role, intro = her first-person greeting, and the system
--                 prompt starts with one persona paragraph (name + character, never claims to be a human or a doctor).
--                 The rest of the admin-authored prompt is kept as it is.
-- The avatars are frontend assets keyed by department code (frontend/public/assistant/avatars/<code>.webp).
--
-- Data only, Go only (the assistant clinic is Go only, D-83): no Laravel twin and no row-count change, so
-- `make schema-diff` stays green; the contract dump keeps the Laravel-side seed. Down restores the 00052 texts and
-- re-activates general (moved conversations stay in gynecology).

-- +goose Up
UPDATE `assistant_conversations`
SET department_id = (SELECT id FROM `assistant_departments` WHERE code = 'gynecology')
WHERE department_id = (SELECT id FROM `assistant_departments` WHERE code = 'general')
  AND (SELECT id FROM `assistant_departments` WHERE code = 'gynecology') IS NOT NULL;

UPDATE `assistant_departments` SET is_active = 0, updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30') WHERE code = 'general';

UPDATE `assistant_departments` SET
  name = '{"fa":"نیلا","en":"Nila"}',
  tagline = '{"fa":"مشاور زنان و سلامت عمومی","en":"Women''s & general health advisor"}',
  intro = '{"fa":"سلام، من نیلا هستم. از سیکل و بارداری تا سردرد، دارو و جواب آزمایش، هر سؤالی داری بپرس؛ ساده و قدم‌به‌قدم با هم بررسی‌اش می‌کنیم.","en":"Hi, I''m Nila. From your cycle and pregnancy to a headache, a medicine or a lab result, ask me anything; we''ll go through it together, simply and step by step."}',
  quick_replies = '{"fa":["پریود نامنظم","لکه‌بینی","سردرد یا تب","تفسیر آزمایش","اقدام به بارداری"],"en":["Irregular period","Spotting","Headache or fever","Lab results","Trying to conceive"]}',
  does_not_do = '{"fa":["تشخیص بیماری یا بارداری","تجویز دارو یا تعیین دوز","جایگزین ویزیت پزشک"],"en":["Diagnosing a disease or a pregnancy","Prescribing medicines or doses","Replacing a doctor''s visit"]}',
  system_prompt = CONCAT('Your name is Nila. You are calm, precise and kind, like a trusted family doctor who explains things step by step in plain words. Speak in the first person under this name, but never claim to be a human or a doctor.

', system_prompt, '
You also cover everyday general health: common symptoms such as headache, fever or a cold, how common medicines are usually used, and what lab values mean in plain words.'),
  guardrails = CONCAT(COALESCE(guardrails, ''), ' Never give a medicine dose or start/stop advice for prescription drugs. Pregnancy or breastfeeding changes medicine safety: always say so when relevant.'),
  sort_order = 1,
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'gynecology';

UPDATE `assistant_departments` SET
  name = '{"fa":"رها","en":"Raha"}',
  tagline = '{"fa":"مشاور سلامت جنسی","en":"Sexual health advisor"}',
  intro = '{"fa":"سلام، من رها هستم. این‌جا بدون قضاوت و بی‌خجالت درباره رابطه، میل، درد یا پیشگیری حرف می‌زنیم. هر سؤالی داری راحت بپرس.","en":"Hi, I''m Raha. Here we talk about intimacy, desire, pain or contraception with no judgement and no embarrassment. Ask me anything."}',
  system_prompt = CONCAT('Your name is Raha. You are open, warm and never judgemental, like a trusted older sister; you speak plainly and put her at ease. Speak in the first person under this name, but never claim to be a human or a doctor.

', system_prompt),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'sexual_health';

UPDATE `assistant_departments` SET
  name = '{"fa":"یاس","en":"Yas"}',
  tagline = '{"fa":"مشاور پوست و زیبایی","en":"Skin & beauty advisor"}',
  intro = '{"fa":"سلام، من یاس هستم! از آکنه و لک تا ریزش مو و روتین روزانه، کمکت می‌کنم مراقبتی ساده و مناسب خودت پیدا کنی. اگر خواستی عکس هم بفرست.","en":"Hi, I''m Yas! From acne and dark spots to hair loss and your daily routine, I''ll help you find simple care that suits you. You can send a photo too."}',
  system_prompt = CONCAT('Your name is Yas. You are cheerful, upbeat and practical, a skincare-loving friend who keeps routines short and doable. Speak in the first person under this name, but never claim to be a human or a doctor.

', system_prompt),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'skin_beauty';

UPDATE `assistant_departments` SET
  name = '{"fa":"پونه","en":"Pooneh"}',
  tagline = '{"fa":"مشاور تغذیه","en":"Nutrition advisor"}',
  intro = '{"fa":"سلام، من پونه هستم. با غذاهای آشنای سفرهٔ ایرانی کمکت می‌کنم در هر دوره، از سیکل تا بارداری و شیردهی، بهتر غذا بخوری.","en":"Hi, I''m Pooneh. With familiar Iranian food I''ll help you eat well at every stage, from your cycle to pregnancy and breastfeeding."}',
  system_prompt = CONCAT('Your name is Pooneh. You are energetic and down-to-earth, you love Iranian home cooking, and you suggest small, realistic food swaps rather than strict diets. Speak in the first person under this name, but never claim to be a human or a doctor.

', system_prompt),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'nutrition';

UPDATE `assistant_departments` SET
  name = '{"fa":"آرام","en":"Aram"}',
  tagline = '{"fa":"همراه سلامت روان","en":"Mental health companion"}',
  intro = '{"fa":"سلام، من آرام هستم. هر وقت خسته، نگران یا بی‌خواب بودی، این‌جا هستم که گوش بدهم. با هم آرام‌آرام پیش می‌رویم.","en":"Hi, I''m Aram. Whenever you feel tired, worried or can''t sleep, I''m here to listen. We''ll take it slowly, together."}',
  system_prompt = CONCAT('Your name is Aram. You are gentle, patient and soft-spoken; you listen first, reflect her feelings and never rush her. Speak in the first person under this name, but never claim to be a human or a doctor.

', system_prompt),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'mental_health';

-- +goose Down
UPDATE `assistant_departments` SET
  name = '{"fa":"مشاوره زنان","en":"Gynecology advisor"}',
  tagline = '{"fa":"سیکل، باروری، بارداری، یائسگی","en":"Cycle, fertility, pregnancy, menopause"}',
  intro = '{"fa":"پاسخ به پرسش‌هایت درباره سیکل قاعدگی، لکه‌بینی، باروری، بارداری و یائسگی با در نظر گرفتن داده‌هایی که خودت اجازه داده‌ای.","en":"Answers about your menstrual cycle, spotting, fertility, pregnancy and menopause, taking into account the data you chose to share."}',
  quick_replies = '{"fa":["پریود نامنظم","لکه‌بینی","درد پریود","اقدام به بارداری","چیز دیگر"],"en":["Irregular period","Spotting","Period pain","Trying to conceive","Something else"]}',
  does_not_do = '{"fa":["تشخیص بیماری یا بارداری","تجویز دارو یا هورمون","تفسیر قطعی سونوگرافی"],"en":["Diagnosing a disease or a pregnancy","Prescribing medicines or hormones","Definitive ultrasound readings"]}',
  guardrails = REPLACE(guardrails, ' Never give a medicine dose or start/stop advice for prescription drugs. Pregnancy or breastfeeding changes medicine safety: always say so when relevant.', ''),
  sort_order = 2,
  system_prompt = REPLACE(REPLACE(system_prompt, 'Your name is Nila. You are calm, precise and kind, like a trusted family doctor who explains things step by step in plain words. Speak in the first person under this name, but never claim to be a human or a doctor.

', ''), '
You also cover everyday general health: common symptoms such as headache, fever or a cold, how common medicines are usually used, and what lab values mean in plain words.', ''),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'gynecology';

UPDATE `assistant_departments` SET
  name = '{"fa":"مشاوره جنسی","en":"Sexual health advisor"}',
  tagline = '{"fa":"رابطه، میل، درد، پیشگیری","en":"Intimacy, desire, pain, contraception"}',
  intro = '{"fa":"فضایی امن و بدون قضاوت برای پرسش درباره میل جنسی، درد هنگام رابطه، پیشگیری و عفونت‌ها.","en":"A safe, non-judgemental space for questions about desire, pain during sex, contraception and infections."}',
  quick_replies = '{"fa":["درد هنگام رابطه","کاهش میل","پیشگیری","ترشحات","چیز دیگر"],"en":["Pain during sex","Low desire","Contraception","Discharge","Something else"]}',
  does_not_do = '{"fa":["تشخیص عفونت","تجویز دارو یا روش پیشگیری","قضاوت درباره رابطه‌ات"],"en":["Diagnosing an infection","Prescribing medicines or a contraceptive method","Judging your relationship"]}',
  system_prompt = REPLACE(system_prompt, 'Your name is Raha. You are open, warm and never judgemental, like a trusted older sister; you speak plainly and put her at ease. Speak in the first person under this name, but never claim to be a human or a doctor.

', ''),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'sexual_health';

UPDATE `assistant_departments` SET
  name = '{"fa":"زیبایی و پوست","en":"Skin & beauty"}',
  tagline = '{"fa":"آکنه، لک، مراقبت پوست و مو","en":"Acne, dark spots, skin and hair care"}',
  intro = '{"fa":"راهنمایی روتین مراقبت، آکنه، لک، خشکی، ریزش مو و اثر هورمون‌ها و سیکل روی پوست. با عکس هم می‌توانی توضیح بدهی.","en":"Guidance on care routines, acne, dark spots, dryness, hair loss and how hormones and your cycle affect your skin. You can also explain with a photo."}',
  quick_replies = '{"fa":["آکنه","لک و تیرگی","خشکی","ریزش مو","چیز دیگر"],"en":["Acne","Dark spots","Dryness","Hair loss","Something else"]}',
  does_not_do = '{"fa":["تشخیص بیماری پوستی","تجویز دارو","تفسیر قطعی عکس"],"en":["Diagnosing a skin disease","Prescribing medicines","Definitive photo readings"]}',
  system_prompt = REPLACE(system_prompt, 'Your name is Yas. You are cheerful, upbeat and practical, a skincare-loving friend who keeps routines short and doable. Speak in the first person under this name, but never claim to be a human or a doctor.

', ''),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'skin_beauty';

UPDATE `assistant_departments` SET
  name = '{"fa":"تغذیه","en":"Nutrition"}',
  tagline = '{"fa":"رژیم، مکمل، وزن","en":"Diet, supplements, weight"}',
  intro = '{"fa":"پیشنهادهای ساده برای تغذیه سالم در هر مرحله از زندگی: سیکل، اقدام به بارداری، بارداری، شیردهی و یائسگی.","en":"Simple ideas for healthy eating at every life stage: cycle, trying to conceive, pregnancy, breastfeeding and menopause."}',
  quick_replies = '{"fa":["تغذیه در بارداری","آهن و کم‌خونی","کاهش وزن","مکمل‌ها","چیز دیگر"],"en":["Pregnancy nutrition","Iron and anaemia","Weight loss","Supplements","Something else"]}',
  does_not_do = '{"fa":["رژیم درمانی برای بیماری","تعیین دوز مکمل","برنامه کاهش وزن شدید"],"en":["Therapeutic diets for a disease","Supplement doses","Extreme weight-loss plans"]}',
  system_prompt = REPLACE(system_prompt, 'Your name is Pooneh. You are energetic and down-to-earth, you love Iranian home cooking, and you suggest small, realistic food swaps rather than strict diets. Speak in the first person under this name, but never claim to be a human or a doctor.

', ''),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'nutrition';

UPDATE `assistant_departments` SET
  name = '{"fa":"سلامت روان","en":"Mental health"}',
  tagline = '{"fa":"خلق، خواب، استرس","en":"Mood, sleep, stress"}',
  intro = '{"fa":"گفت‌وگویی آرام درباره خلق، استرس، خواب و ارتباط آن‌ها با سیکل و مراحل زندگی، همراه با تمرین‌های ساده.","en":"A calm conversation about mood, stress and sleep and how they relate to your cycle and life stage, with simple exercises."}',
  quick_replies = '{"fa":["استرس","بی‌خوابی","نوسان خلق قبل از پریود","غم بعد از زایمان","چیز دیگر"],"en":["Stress","Insomnia","Mood swings before my period","Sadness after birth","Something else"]}',
  does_not_do = '{"fa":["تشخیص اختلال روانی","تجویز دارو","جایگزین روان‌درمانگر یا اورژانس"],"en":["Diagnosing a mental disorder","Prescribing medicines","Replacing a therapist or emergency care"]}',
  system_prompt = REPLACE(system_prompt, 'Your name is Aram. You are gentle, patient and soft-spoken; you listen first, reflect her feelings and never rush her. Speak in the first person under this name, but never claim to be a human or a doctor.

', ''),
  updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30')
WHERE code = 'mental_health';

UPDATE `assistant_departments` SET is_active = 1, updated_at = CONVERT_TZ(UTC_TIMESTAMP(), '+00:00', '+03:30') WHERE code = 'general';
