import type { ChatInput, ChatTurn } from '../api/playground';

/** What every request of the screen is sent with (the left column). */
export interface PlaygroundSettings {
  departmentId: number;
  modelId: number | null;
  locale: string;
  draft: boolean;
  prompt: string;
  guardrails: string;
  /** IRR per USD for the toman column (null = no toman). */
  fx: number | null;
}

export function toInput(s: PlaygroundSettings, messages: ChatTurn[]): ChatInput {
  return {
    department_id: s.departmentId,
    model_id: s.modelId,
    locale: s.locale,
    draft: s.draft,
    ...(s.draft ? { system_prompt: s.prompt, guardrails: s.guardrails.trim() ? s.guardrails : null } : {}),
    messages,
  };
}
