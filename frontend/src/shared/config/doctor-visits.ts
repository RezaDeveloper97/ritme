/**
 * Online doctor visits are switched off for now (user decision 2026-12-03: no online visits, no refunds, no
 * cancellations). Mirrors backend-go `telemed.VisitsAvailable`: while false the API answers 403 `visits_unavailable`
 * for slots, quote, booking, verify, reschedule, chat and video; the web app hides every booking entry point and the
 * book / return / chat routes are a 404. Switch both sides on together, and put the autopilot entries back.
 */
export const DOCTOR_VISITS_AVAILABLE: boolean = false;
