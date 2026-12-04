// Public API of the `care-reminder` entity (M3). Import only from here (CLAUDE.md §3.3).

// ── Model: types & enums ───────────────────────────────────────
export {
  ALL_WEEKDAYS,
  DAY_EVERY_MAX,
  DOSE_UNITS,
  FREQUENCY_UNITS,
  HOUR_EVERY_OPTIONS,
  MEALS,
  APPOINTMENT_KINDS,
  APPOINTMENT_STATUSES,
  APPOINTMENT_TOPICS,
  MEDICATION_DURATIONS,
  MEDICATION_FORMS,
  REMIND_BEFORE,
  type Appointment,
  type AppointmentKind,
  type AppointmentScope,
  type AppointmentStatus,
  type AppointmentTopic,
  type CareEnums,
  type CareOption,
  type CareToday,
  type DoseUnit,
  type FrequencyUnit,
  type Meal,
  type MedicationDose,
  type MedicationFrequency,
  type Medication,
  type MedicationDuration,
  type MedicationForm,
  type NextAppointment,
  type PrepItem,
  type RemindBefore,
  type TodayDose,
  type Weekday,
} from './model/types';
export { applyIntake, type IntakeChange } from './model/intake';
export {
  doseDetail,
  frequencySummary,
  isDoseDay,
  medicationSchedule,
  nextDoseAt,
  relativeDose,
  type FrequencySummary,
  type MedicationSchedule,
  type RelativeDose,
} from './model/schedule';
export { parseSlot, slotPeriod, type SlotPeriod } from './model/slot';

// ── API: keys, parsers, reads ──────────────────────────────────
export { careKeys, type MedicationFilters } from './api/keys';
export { appointmentSchema, careTodaySchema, medicationSchema } from './api/schema';
export {
  fetchAppointment,
  fetchAppointments,
  fetchCareToday,
  fetchMedication,
  fetchMedications,
  useAppointment,
  useAppointments,
  useCareToday,
  useMedication,
  useMedications,
} from './api/queries';
// goose 00152 «مکمل‌های من»: ready-made supplement reminders per life mode.
export {
  SUPPLEMENT_TEMPLATE_GROUP,
  supplementPrefill,
  type SupplementPrefill,
  type SupplementTemplate,
} from './model/supplement-template';
export { supplementTemplatesSchema, useSupplementTemplates } from './api/supplement-templates';
