"use client";
import type { StudioShellMode } from '@/lib/orafo/studio-shell-mode';
import './personal-center.css';

const OPTIONS: { id: StudioShellMode; label: string }[] = [
  { id: 'agent', label: 'Agent' },
  { id: 'bot', label: 'Bot' },
];

/** Agent|Bot shell switch — reuses Site-6 personal-mode-switch track (design-std §20). No tip copy. */
export function StudioShellModeSwitch(props: {
  mode: StudioShellMode;
  onChange: (mode: StudioShellMode) => void;
  disabled?: boolean;
}) {
  return (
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
  );
}
