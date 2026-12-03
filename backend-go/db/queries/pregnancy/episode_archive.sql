-- Pregnancy episode archive (finding BE05-1, goose 00144): when a new pregnancy starts, the previous pregnancy's
-- week-keyed rows move to the *_archive tables (internal/pregnancy/episode.go). Every query is scoped by user_id.
-- The episode marker is the profile's LMP / due date read in the same statement, before the new episode is saved.

-- name: ArchivePregnancyWeeklyLogs :execrows
INSERT INTO `pregnancy_weekly_logs_archive` (
  user_id, source_id, episode_lmp_date, episode_due_date, archived_at,
  log_date, pregnancy_week, weight, swelling_locations, has_swelling, has_shortness_of_breath,
  has_blood_pressure_device, systolic_pressure, diastolic_pressure, fasting_blood_sugar, post_meal_blood_sugar,
  overall_mood, has_anxiety, anxiety_severity, has_mood_swings, mood_swings_severity,
  has_depression_feelings, depression_severity, notes, created_at, updated_at
)
SELECT w.user_id, w.id, pp.lmp_date, pp.estimated_due_date, sqlc.arg(archived_at),
  w.log_date, w.pregnancy_week, w.weight, w.swelling_locations, w.has_swelling, w.has_shortness_of_breath,
  w.has_blood_pressure_device, w.systolic_pressure, w.diastolic_pressure, w.fasting_blood_sugar, w.post_meal_blood_sugar,
  w.overall_mood, w.has_anxiety, w.anxiety_severity, w.has_mood_swings, w.mood_swings_severity,
  w.has_depression_feelings, w.depression_severity, w.notes, w.created_at, w.updated_at
FROM `pregnancy_weekly_logs` w
LEFT JOIN `pregnancy_profiles` pp ON pp.user_id = w.user_id
WHERE w.user_id = sqlc.arg(user_id)
ORDER BY w.id;

-- name: DeletePregnancyWeeklyLogsForArchive :execrows
-- Runs right after ArchivePregnancyWeeklyLogs in the same transaction.
DELETE FROM `pregnancy_weekly_logs` WHERE user_id = sqlc.arg(user_id);

-- name: ArchivePregnancyWeekUserState :execrows
INSERT INTO `pregnancy_week_user_state_archive` (
  user_id, source_id, episode_lmp_date, episode_due_date, archived_at, week, done_task_keys, created_at, updated_at
)
SELECT s.user_id, s.id, pp.lmp_date, pp.estimated_due_date, sqlc.arg(archived_at), s.week, s.done_task_keys,
  s.created_at, s.updated_at
FROM `pregnancy_week_user_state` s
LEFT JOIN `pregnancy_profiles` pp ON pp.user_id = s.user_id
WHERE s.user_id = sqlc.arg(user_id)
ORDER BY s.id;

-- name: DeletePregnancyWeekUserStateForArchive :execrows
-- Runs right after ArchivePregnancyWeekUserState in the same transaction.
DELETE FROM `pregnancy_week_user_state` WHERE user_id = sqlc.arg(user_id);
