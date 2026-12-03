/**
 * «ارسال برای پزشک» (the summary handoff) is closed until a doctor side reads handoffs (user decision 2026-12-03,
 * BE06-5): the API answers 403 `handoff_unavailable` (backend-go `assistant.HandoffAvailable`). While false the
 * summary shows no handoff action and `/assistant/chat/[id]/handoff` is a 404. Switch both sides on together, and
 * put the summary CTA (`pilot('assistant.open:handoff')`) and its autopilot catalog entry back.
 */
export const ASSISTANT_HANDOFF_AVAILABLE: boolean = false;
