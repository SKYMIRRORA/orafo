'use client';

import { useState } from 'react';
import { shouldAttemptThumb, thumbBrokenLabel, type ThumbKind } from '@/lib/orafo/thumb-fallback';

type HonestThumbProps = {
  src?: string | null;
  alt?: string;
  kind?: ThumbKind;
  className?: string;
  placeholderClassName?: string;
  loading?: 'lazy' | 'eager';
};

/** Image that falls back to a readable placeholder when missing or broken — parity with generation-history. */
export function HonestThumb(props: HonestThumbProps) {
  const kind = props.kind ?? 'generic';
  const label = thumbBrokenLabel(kind);
  const [failed, setFailed] = useState(false);
  const attempt = shouldAttemptThumb(props.src) && !failed;
  if (!attempt) {
    return (
      <span
        className={props.placeholderClassName ?? 'honest-thumb-fallback'}
        role="img"
        aria-label={label}
        title={label}
      />
    );
  }
  return (
    <img
      src={props.src!}
      alt={props.alt ?? ''}
      loading={props.loading ?? 'lazy'}
      className={props.className}
      onError={() => setFailed(true)}
    />
  );
}
