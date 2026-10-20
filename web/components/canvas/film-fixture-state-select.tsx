export function FilmFixtureStateSelect({ value, allowedStates, label, onChange }: { value: string; allowedStates: readonly string[]; label: string; onChange: (value: string) => void }) {
  const outdated = !allowedStates.includes(value);
  return <><select aria-label={label} aria-invalid={outdated || undefined} value={value} onChange={event => onChange(event.target.value)}>
    {outdated && <option value={value} disabled>已过期：{value}（请明确重新选择）</option>}
    {allowedStates.map(state => <option key={state} value={state}>{state}</option>)}
  </select>{outdated && <small role="status">原状态已不在场景定义中。保留原值，请明确选择新状态后保存；不会自动替换。</small>}</>;
}
