export type LeaveChoice = 'save' | 'discard' | 'cancel';

export type EditorSession = {
  label: string;
  dirty: boolean;
  busy: boolean;
  save: () => Promise<boolean>;
  discard: () => void;
};

// Saving must finish successfully before the editor that owns the changes unmounts.
export async function resolveEditorLeave(session: EditorSession, choice: LeaveChoice): Promise<boolean> {
  if (choice === 'cancel' || session.busy) return false;
  if (!session.dirty) return true;
  if (choice === 'save') return session.save();
  session.discard();
  return true;
}
