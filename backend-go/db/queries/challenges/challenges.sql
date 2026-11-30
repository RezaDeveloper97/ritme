-- «پیشنهاد امروز» (today's suggestion, D-219): the active suggestions the one picker (internal/challenges) chooses
-- from, in admin order. The legacy cycle_day_from / cycle_day_to columns and the challenges v2 tables
-- (challenge_programs, challenge_tasks, challenge_enrollments, challenge_task_completions, challenge_reward_grants)
-- stay in the schema for production Laravel; Go no longer reads them.

-- name: ListActiveSuggestions :many
SELECT id, title, description, category, conditions
FROM `challenges`
WHERE is_active = 1
ORDER BY sort_order, id;
