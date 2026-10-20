import "./xiaopai-avatar.css"

export type XiaopaiAvatarState = "idle" | "thinking" | "working" | "confirmation" | "done" | "attention"

export interface XiaopaiAvatarProps {
  state?: XiaopaiAvatarState
  size?: 32 | 48 | 56
  className?: string
}

const geometry = {
  32: {
    body: { x: 3, y: 7, width: 26, height: 22, rx: 8 },
    face: { x: 6, y: 11, width: 20, height: 13, rx: 5 },
    ear: "M7 10 6 2 16 6 13 11Z",
    fold: "m7 3 8 3-5 2Z",
    highlight: "M8 10q3-1 6-1",
    eye: { left: 11, right: 18.5, y: 15, width: 2.5, height: 5.5 },
    thinking: "M11.5 18h2m5.5-3v4",
    working: "m11.5 16.5 2 1m5-1 2 1",
    done: "M11 18.5q1.5-3 3 0m4-0q1.5-3 3 0",
    smile: "M14.5 21.5q1.5 1.5 3 0",
    cheeks: { left: 8.5, right: 23.5, y: 20.5, rx: 1.5, ry: 0.8 },
    badge: { x: 27, y: 9, radius: 4 },
  },
  48: {
    body: { x: 4, y: 10, width: 40, height: 32, rx: 12 },
    face: { x: 9, y: 17, width: 30, height: 19, rx: 7 },
    ear: "M10 15 8 4q0-3 3-2l12 5-4 9Z",
    fold: "m10 3 12 4-7 3Z",
    highlight: "M11 15q4-3 10-3",
    eye: { left: 17, right: 28, y: 22, width: 3.5, height: 8 },
    thinking: "M17.5 25.5h3m9-4v6",
    working: "m17.5 23 3 2m8-2 3 2",
    done: "M16.5 27q3-5 6 0m5 0q3-5 6 0",
    smile: "M21 32q3 3 6 0",
    cheeks: { left: 14, right: 35, y: 30.5, rx: 2.5, ry: 1.25 },
    badge: { x: 41, y: 11, radius: 5 },
  },
  56: {
    body: { x: 5, y: 11, width: 46, height: 37, rx: 14 },
    face: { x: 11, y: 19, width: 34, height: 22, rx: 8 },
    ear: "M12 17 9 5q-1-4 3-3l15 6-5 10Z",
    fold: "m12 3 15 5-8 3Z",
    highlight: "M13 17q4-3 11-3",
    eye: { left: 20, right: 32, y: 25, width: 4, height: 9 },
    thinking: "M20 29h4m10-4v7",
    working: "m20 27 4 2m8-2 4 2",
    done: "M19 31q3-6 6 0m6 0q3-6 6 0",
    smile: "M24.5 36q3.5 3.5 7 0",
    cheeks: { left: 17, right: 39, y: 34, rx: 2.75, ry: 1.5 },
    badge: { x: 48, y: 13, radius: 6 },
  },
} as const

/** Decorative companion; the enclosing control supplies its accessible name and status. */
export function XiaopaiAvatar({ state = "idle", size = 56, className }: XiaopaiAvatarProps) {
  const shape = geometry[size]
  const compact = size === 32
  const expressiveEyes = state === "thinking" || state === "working" || state === "done"
  const eyeWidth = shape.eye.width + (state === "confirmation" ? (compact ? 0.5 : 1) : 0)
  const eyeHeight = shape.eye.height + (state === "confirmation" ? (compact ? 1 : 2) : 0)

  return (
    <span
      className={["xiaopai-avatar", className].filter(Boolean).join(" ")}
      data-state={state}
      data-size={size}
      aria-hidden="true"
    >
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} fill="none" aria-hidden="true" focusable="false">
        <g className="xiaopai-avatar__pose">
          {!compact && (
            <g className="xiaopai-avatar__feet">
              <rect x={size === 48 ? 12 : 14} y={size === 48 ? 37 : 43} width={size === 48 ? 9 : 10} height={size === 48 ? 9 : 10} rx={5} />
              <rect x={size === 48 ? 28 : 33} y={size === 48 ? 37 : 43} width={size === 48 ? 9 : 10} height={size === 48 ? 9 : 10} rx={5} />
            </g>
          )}
          <path className="xiaopai-avatar__body" d={shape.ear} />
          <path className="xiaopai-avatar__fold" d={shape.fold} />
          <rect className="xiaopai-avatar__body" {...shape.body} />
          {!compact && <path className="xiaopai-avatar__highlight" d={shape.highlight} strokeWidth={size === 48 ? 1.5 : 2} strokeLinecap="round" />}
          <rect className="xiaopai-avatar__face" {...shape.face} />
          <g className="xiaopai-avatar__cheeks">
            <ellipse cx={shape.cheeks.left} cy={shape.cheeks.y} rx={shape.cheeks.rx} ry={shape.cheeks.ry} />
            <ellipse cx={shape.cheeks.right} cy={shape.cheeks.y} rx={shape.cheeks.rx} ry={shape.cheeks.ry} />
          </g>
          {expressiveEyes ? (
            <path
              className="xiaopai-avatar__expression"
              d={shape[state]}
              strokeWidth={compact ? 2 : state === "done" ? 3 : 3.5}
              strokeLinecap="round"
            />
          ) : (
            <g className="xiaopai-avatar__eyes">
              <rect x={shape.eye.left - (eyeWidth - shape.eye.width) / 2} y={shape.eye.y - (eyeHeight - shape.eye.height) / 2} width={eyeWidth} height={eyeHeight} rx={eyeWidth / 2} />
              <rect x={shape.eye.right - (eyeWidth - shape.eye.width) / 2} y={shape.eye.y - (eyeHeight - shape.eye.height) / 2} width={eyeWidth} height={eyeHeight} rx={eyeWidth / 2} />
            </g>
          )}
          {(state === "idle" || state === "confirmation" || state === "done") && (
            <path className="xiaopai-avatar__smile" d={shape.smile} strokeWidth={compact ? 1 : 1.5} strokeLinecap="round" />
          )}
          {state === "attention" && (
            <g className="xiaopai-avatar__attention">
              <circle cx={shape.badge.x} cy={shape.badge.y} r={shape.badge.radius} />
              <path
                className="xiaopai-avatar__attention-mark"
                d={`M${shape.badge.x} ${shape.badge.y - shape.badge.radius * 0.5}v${shape.badge.radius * 0.6}`}
                strokeWidth={compact ? 1.25 : 1.7}
                strokeLinecap="round"
              />
              <circle className="xiaopai-avatar__attention-dot" cx={shape.badge.x} cy={shape.badge.y + shape.badge.radius * 0.5} r={compact ? 0.65 : 0.85} />
            </g>
          )}
        </g>
      </svg>
    </span>
  )
}
