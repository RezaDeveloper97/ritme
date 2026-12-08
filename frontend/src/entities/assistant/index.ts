// Public API of the `assistant` entity (bloom B-N7-07) — the AI health assistant read model. Import only from here.
export * from './api/schema';
export { assistantKeys } from './api/keys';
export {
  uploadPhoto,
  useAssistantConsent,
  useAssistantProfile,
  useConversation,
  useConversations,
  useDeleteConversations,
  useDepartment,
  useGrantConsent,
  useHub,
  useSaveProfile,
  useStartConversation,
} from './api/queries';
export { EMERGENCY_PHONE, TRIAGE_TONE, deptIcon, scalarOf, stashDraft, takeDraft, type Draft } from './model/format';
export { deptAvatar } from './model/persona';
export { AssistantAvatar } from './ui/AssistantAvatar';
export { PersonaHeader } from './ui/PersonaHeader';
export { BodySkeleton, ConsentCard, Disclaimer, EmergencyBanner, EmergencyMark, LoadError, TriagePill, useAssistantError } from './ui/AssistantBits';
export { ConversationRow, useWhen } from './ui/ConversationRow';
