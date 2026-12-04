import type { Department } from '../api/schema';
import { AssistantAvatar } from './AssistantAvatar';
import '@/shared/ui/styles/as.css';

/** Top of a chat: the character's portrait and role (her name is the screen title) — who she is talking to. */
export function PersonaHeader({ dept }: { dept: Pick<Department, 'code' | 'icon' | 'tagline'> }) {
  return (
    <div className="as-persona">
      <AssistantAvatar dept={dept} size="lg" />
      {dept.tagline ? <span>{dept.tagline}</span> : null}
    </div>
  );
}
