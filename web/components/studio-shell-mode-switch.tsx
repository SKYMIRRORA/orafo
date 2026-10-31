"use client";
import type { StudioShellMode, StudioShellModePersistKind } from '@/lib/orafo/studio-shell-mode';
import { resolveHomeDualModeSurface, studioShellModePersistCopy } from '@/lib/orafo/studio-shell-mode';
import './personal-center.css';

const OPTIONS: { id: StudioShellMode; label: string }[] = [
  { id: 'agent', label: resolveHomeDualModeSurface('agent').label },
  { id: 'bot', label: resolveHomeDualModeSurface('bot').label },
];

/** Agent|Bot shell switch — reuses Site-6 personal-mode-switch track (design-std §20). No tip copy when prefs ok. */
export function StudioShellModeSwitch(props: {
  mode: StudioShellMode;
  onChange: (mode: StudioShellMode) => void;
  disabled?: boolean;
  /** Fail-only honesty; omit when ok/missing. Not a permanent tip banner. */
  persistKind?: StudioShellModePersistKind | null;
}) {
  const note = props.persistKind ? studioShellModePersistCopy(props.persistKind) : null;
  return (
    <div className="personal-mode-switch-wrap" data-mode-persist={props.persistKind ?? 'ok'}>
      <div className="personal-mode-switch" role="group" aria-label="工作室模式">
        {OPTIONS.map(option => (
          <button
            key={option.id}
            type="button"
            aria-pressed={props.mode === option.id}
            disabled={props.disabled}
            onClick={() => {
              if (option.id !== props.mode) props.onChange(option.id);
            }}
          >
            <span>{option.label}</span>
          </button>
        ))}
      </div>
      {note && (
        <p
          role={props.persistKind === 'write-fail' ? 'alert' : 'status'}
          data-mode-persist={props.persistKind}
          className="personal-mode-persist-note"
        >
          {note}
        </p>
      )}
    </div>
  );
}