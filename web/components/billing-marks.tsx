import { useId, type ReactNode } from 'react';

const stroke = {
  fill: 'none' as const,
  stroke: 'currentColor',
  strokeLinecap: 'round' as const,
  strokeLinejoin: 'round' as const,
};

export function tierMeta(id: string) {
  const known: Record<string, { seal: string; rank: string; line: string; english: string }> = {
    chenghuai: { seal: '澄', rank: '第一境', line: '留住灵感，慢慢成形', english: 'STILL WATER' },
    yishi: { seal: '遗', rank: '第二境', line: '越过日常，走进故事', english: 'BEYOND THE MIST' },
    yufeng: { seal: '御', rank: '第三境', line: '让创作，乘风而行', english: 'RIDE THE WIND' },
    lingxu: { seal: '凌', rank: '第四境', line: '为更辽阔的构想留白', english: 'INTO THE AETHER' },
    yuhua: { seal: '羽', rank: '第五境', line: '把想象，尽数展开', english: 'BECOME LIGHT' },
  };
  return known[id] ?? { seal: '境', rank: '会员', line: '按创作需要选择积分', english: 'YOUR CREATIVE REALM' };
}

export function TierMark({ id, size = 40 }: { id: string; size?: number }) {
  const props = { width: size, height: size, viewBox: '0 0 48 48', className: 'tier-mark', 'aria-hidden': true as const, ...stroke, strokeWidth: 1.8 };
  if (id === 'chenghuai') return <svg {...props}>
    <path d="M24 5.5c-3.6 5.9-8 9.7-8 14.2a8 8 0 0 0 16 0c0-4.5-4.4-8.3-8-14.2Z"/>
    <path d="M20 20.5a4 4 0 0 0 4 4" opacity=".55"/>
    <path d="M14 30c-5.5 1.1-8.5 2.9-8.5 5 0 3.8 8.3 7 18.5 7s18.5-3.2 18.5-7c0-2.1-3-3.9-8.5-5" opacity=".5"/>
    <ellipse cx="24" cy="34.5" rx="10" ry="3.3"/>
  </svg>;
  if (id === 'yishi') return <svg {...props}>
    <circle cx="34" cy="12" r="5"/>
    <path d="m5 34 11-18 12.5 18M21 34l9-13 13 13"/>
    <path d="m12.6 21.5 3.5 3.5 3-3.8M8 40h31" opacity=".5"/>
  </svg>;
  if (id === 'yufeng') return <svg {...props}>
    <path d="M5 15.5c10.7-8 20.2 1.8 29-3.5 2.4-1.4 2.9-4.2 1.2-6"/>
    <path d="M4 26c12.2-12 23.5 3.5 35.5-6.5 3-2.5 3.6-6.4 1.8-8.9"/>
    <path d="M8 36c9.5-10 19.5 2.7 27.5-3.8 2.5-2 2.3-5.2.5-6.6"/>
    <path d="M17 41.5h9" opacity=".45"/>
  </svg>;
  if (id === 'lingxu') return <svg {...props}>
    <path d="M14 39V19a10 10 0 0 1 20 0v20"/>
    <path d="M20 36V20a4 4 0 0 1 8 0v16" opacity=".5"/>
    <ellipse cx="24" cy="31" rx="20" ry="6" transform="rotate(-23 24 31)"/>
    <path d="M38 4v6m-3-3h6M6 15v4m-2-2h4" strokeWidth="1.4"/>
  </svg>;
  if (id === 'yuhua') return <svg {...props}>
    <path d="M24 42c-4.5-12-4.1-25 0-36 4.1 11 4.5 24 0 36Z"/>
    <path d="M24 42C13.8 34.6 9.9 23.3 10 12c7.3 7 12.7 17.1 14 30ZM24 42c10.2-7.4 14.1-18.7 14-30-7.3 7-12.7 17.1-14 30Z"/>
    <path d="M24 42C12.5 40 6.7 32.2 4.5 23.5 13 27 20.2 33.2 24 42ZM24 42c11.5-2 17.3-9.8 19.5-18.5C35 27 27.8 33.2 24 42Z" opacity=".55"/>
  </svg>;
  return <RealmsMark size={size} />;
}

/** Card-size compositions, drawn independently from the compact membership marks. */
export function TierArtwork({ id }: { id: string }) {
  const uid = useId().replace(/:/g, '');
  const light = `${uid}-light`;
  const shade = `${uid}-shade`;
  const haze = `${uid}-haze`;
  const palettes: Record<string, [string, string]> = {
    chenghuai: ['#c5e8e2', '#518c83'],
    yishi: ['#c9dbe9', '#657e9a'],
    yufeng: ['#c3ffdf', '#4aa68a'],
    lingxu: ['#e2d8ff', '#8b7aaf'],
    yuhua: ['#eedab0', '#9e7940'],
  };
  const [bright, dark] = palettes[id] ?? palettes.chenghuai;
  const props = { viewBox: '0 0 240 140', className: 'tier-artwork', 'aria-hidden': true as const, fill: 'none', strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const };
  const defs = <defs>
    <linearGradient id={light} x1="52" y1="20" x2="184" y2="119" gradientUnits="userSpaceOnUse"><stop stopColor={bright}/><stop offset="1" stopColor={dark}/></linearGradient>
    <linearGradient id={shade} x1="120" y1="28" x2="120" y2="126" gradientUnits="userSpaceOnUse"><stop stopColor={bright} stopOpacity=".32"/><stop offset="1" stopColor={dark} stopOpacity=".015"/></linearGradient>
    <radialGradient id={haze}><stop stopColor={bright} stopOpacity=".1"/><stop offset="1" stopColor={bright} stopOpacity="0"/></radialGradient>
  </defs>;
  if (id === 'chenghuai') return <svg {...props}>
    {defs}
    <ellipse cx="120" cy="78" rx="100" ry="62" fill={`url(#${haze})`}/>
    <g stroke={bright} strokeWidth=".7">
      <ellipse cx="120" cy="106" rx="91" ry="21" opacity=".09"/>
      <ellipse cx="120" cy="105" rx="69" ry="15.5" opacity=".17"/>
      <ellipse cx="120" cy="104" rx="45" ry="10" opacity=".35"/>
      <path d="M99 102c0-3.4 9.4-6.1 21-6.1s21 2.7 21 6.1-9.4 6.1-21 6.1" opacity=".75"/>
    </g>
    <path d="M120 22c-9.6 16.5-23 28-23 40.5a23 23 0 1 0 46 0c0-12.5-13.4-24-23-40.5Z" fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth="1.35"/>
    <path d="M120 32c-7.2 12.5-16.5 22-16.5 31a16.4 16.4 0 0 0 7 13.5" stroke={bright} strokeWidth=".75" opacity=".36"/>
    <path d="M118 92v8m4-7v5" stroke={bright} strokeWidth=".75" opacity=".5"/>
    <circle cx="120" cy="15" r="1.5" fill={bright} opacity=".8"/>
    <path d="M37 89h11m-5.5-5.5v11M189 68h7m-3.5-3.5v7" stroke={bright} strokeWidth=".65" opacity=".38"/>
    <circle cx="174" cy="38" r="1" fill={bright} opacity=".4"/>
  </svg>;
  if (id === 'yishi') return <svg {...props}>
    {defs}
    <ellipse cx="126" cy="75" rx="105" ry="62" fill={`url(#${haze})`}/>
    <circle cx="160" cy="34" r="16" fill={`url(#${shade})`} stroke={bright} strokeWidth=".8" opacity=".7"/>
    <circle cx="160" cy="34" r="21" stroke={bright} strokeWidth=".5" opacity=".12"/>
    <path d="m22 103 55-68 41 46 25-27 70 49" fill={`url(#${shade})`} stroke={bright} strokeWidth=".85" opacity=".32"/>
    <path d="m45 112 58-59 38 40 20-19 57 38" fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth="1.1" opacity=".75"/>
    <path d="m57 119 49-39 24 19 21-10 42 30" fill={`url(#${shade})`} stroke={bright} strokeWidth=".7" opacity=".45"/>
    <path d="M16 103c33-9 54 7 87 1s60-15 119-3M30 113c31-6 50 3 77 1s60-6 93-2" stroke={bright} strokeWidth=".7" opacity=".42"/>
    <path d="m66 49 10-13 11 13m5 15 11-11 12 12" stroke={bright} strokeWidth=".8" opacity=".52"/>
    <path d="M37 58h21m-13 5h20M174 71h26m-19 5h29" stroke={bright} strokeWidth=".6" opacity=".25"/>
    <circle cx="39" cy="35" r="1" fill={bright} opacity=".5"/>
  </svg>;
  if (id === 'yufeng') return <svg {...props}>
    {defs}
    <ellipse cx="123" cy="73" rx="105" ry="65" fill={`url(#${haze})`}/>
    <circle cx="124" cy="70" r="48" stroke={bright} strokeWidth=".55" opacity=".13"/>
    <path d="M85 28a52 52 0 0 1 87 40M158 113a52 52 0 0 1-76-25" stroke={bright} strokeWidth=".65" strokeDasharray="1 6" opacity=".35"/>
    <path d="M22 66c44-59 82 32 145-10 14-9 26-24 23-42 20 34-7 68-42 67C99 80 69 35 22 66Z" fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth="1.1"/>
    <path d="M20 88c44-58 83 30 146-8 22-13 35-27 37-44 7 40-24 68-60 62C91 89 68 58 20 88Z" fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth="1.25"/>
    <path d="M45 111c34-34 61 18 102-3 15-8 26-19 31-33-1 31-24 48-51 42-34-8-52-24-82-6Z" fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth=".9" opacity=".75"/>
    <path d="M32 63c40-41 79 32 132-3M32 84c40-39 78 31 132 1" stroke={bright} strokeWidth=".55" opacity=".37"/>
    <path d="M65 23h9m-4.5-4.5v9M207 99h7m-3.5-3.5v7" stroke={bright} strokeWidth=".8" opacity=".55"/>
    <circle cx="43" cy="103" r="1.1" fill={bright}/>
    <circle cx="175" cy="120" r="1.2" fill={bright} opacity=".6"/>
  </svg>;
  if (id === 'lingxu') return <svg {...props}>
    {defs}
    <ellipse cx="120" cy="76" rx="94" ry="64" fill={`url(#${haze})`}/>
    <path d="M82 118V57a38 38 0 0 1 76 0v61Z" fill={`url(#${shade})`}/>
    <path d="M82 118V57a38 38 0 0 1 76 0v61" stroke={`url(#${light})`} strokeWidth="1.2"/>
    <path d="M91 117V58a29 29 0 0 1 58 0v59" stroke={bright} strokeWidth=".7" opacity=".35"/>
    <path d="M101 116V59a19 19 0 0 1 38 0v57" stroke={bright} strokeWidth=".6" opacity=".2"/>
    <ellipse cx="120" cy="86" rx="88" ry="23" transform="rotate(-23 120 86)" stroke={bright} strokeWidth=".8" opacity=".4"/>
    <path d="M42 112c13 10 58 5 101-14s70-44 58-54" stroke={bright} strokeWidth="1.2" opacity=".8"/>
    <ellipse cx="120" cy="120" rx="38" ry="5" stroke={bright} strokeWidth=".7" opacity=".25"/>
    <path d="M182 24v10m-5-5h10M52 54v6m-3-3h6M181 113v6m-3-3h6" stroke={bright} strokeWidth=".8" opacity=".75"/>
    <circle cx="120" cy="9" r="1.6" fill={bright}/>
    <circle cx="65" cy="22" r="1" fill={bright} opacity=".5"/>
    <circle cx="211" cy="70" r="1" fill={bright} opacity=".5"/>
  </svg>;
  return <svg {...props}>
    {defs}
    <ellipse cx="120" cy="76" rx="99" ry="68" fill={`url(#${haze})`}/>
    <g stroke={bright} strokeWidth=".5" opacity=".22">
      <path d="m120 119-82-45m82 45-66-72m66 72L86 24m34 95V13m0 106 34-95m-34 95 66-72m-66 72 82-45"/>
      <path d="M44 109a83 83 0 0 1 152 0" strokeDasharray="1 6"/>
    </g>
    <g fill={`url(#${shade})`} stroke={`url(#${light})`} strokeWidth=".95">
      <path d="M120 121C95 99 91 56 120 17c29 39 25 82 0 104Z"/>
      <path d="M120 121C85 111 62 80 66 37c34 20 56 48 54 84Z"/>
      <path d="M120 121c35-10 58-41 54-84-34 20-56 48-54 84Z"/>
      <path d="M120 121C80 124 51 106 38 74c36 3 66 19 82 47Z" opacity=".8"/>
      <path d="M120 121c40 3 69-15 82-47-36 3-66 19-82 47Z" opacity=".8"/>
    </g>
    <g stroke={bright} strokeWidth=".6" opacity=".55">
      <path d="M120 29v89M74 49l45 70m47-70-45 70M48 80l69 39m75-39-69 39"/>
      <path d="m120 51 10-10m-10 23 16-15m-16 28 20-16m-20 30 20-15m-20 30 18-14" opacity=".55"/>
    </g>
    <path d="M113 128h14m-9 4h4" stroke={bright} strokeWidth=".8" opacity=".7"/>
    <circle cx="120" cy="8" r="1.4" fill={bright} opacity=".8"/>
    <path d="M42 40v7m-3.5-3.5h7M198 42v7m-3.5-3.5h7" stroke={bright} strokeWidth=".65" opacity=".5"/>
  </svg>;
}

export function RealmsMark({ size = 16 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" className="realm-mark" aria-hidden="true" {...stroke} strokeWidth="1.5"><path d="M5 20V10a7 7 0 0 1 14 0v10"/><path d="M9 20v-9a3 3 0 0 1 6 0v9" opacity=".5"/><path d="M3 20h18"/><circle cx="12" cy="3" r="1.3" fill="currentColor" stroke="none"/></svg>;
}

export function PouchMark({ size = 16 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" className="pouch-mark" aria-hidden="true" {...stroke} strokeWidth="1.5"><path d="M5 8h14v12H5zM5 8l3-4h8l3 4"/><path d="M5 12h14" opacity=".5"/><path d="M12 14.5v3m-1.5-1.5h3"/></svg>;
}

export function LedgerMark({ size = 16 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" className="ledger-mark" aria-hidden="true" {...stroke} strokeWidth="1.5"><path d="M6 4.5h9.5L19 8v11.5H6z"/><path d="M15 4.5V8h4"/><path d="M9 12h6M9 15.5h4"/></svg>;
}

function Mini({ size = 14, children }: { size?: number; children: ReactNode }) {
  return <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" {...stroke} strokeWidth="1.35">{children}</svg>;
}

export function PictureMark() {
  return <Mini><rect x="1.6" y="2.8" width="12.8" height="10.2" rx="1.2"/><path d="M3.2 11.2 6 8.2l2 1.8 1.7-1.6 3.1 2.8"/><circle cx="10.5" cy="5.8" r=".8" fill="currentColor" stroke="none"/></Mini>;
}

export function FilmMark() {
  return <Mini><rect x="1.6" y="3" width="12.8" height="10" rx="1.2"/><path d="M6.4 6.1v4.4l3.8-2.2z" fill="currentColor" stroke="none"/><path d="M4.5 3v10m7-10v10" strokeWidth=".65" opacity=".4"/></Mini>;
}

export function PriceMark() {
  return <Mini><path d="m6.2 2 6.5 6.5-4.2 4.2L2 6.2V2z"/><circle cx="5" cy="5" r=".9" fill="currentColor" stroke="none"/><path d="m10.3 3.3 4 4v3l-3 3" opacity=".5"/></Mini>;
}

export function CycleMark() {
  return <Mini><path d="M12.6 6.2A4.8 4.8 0 1 0 12.8 10"/><path d="M12.6 3.4v3.1H9.5"/><path d="M8 5.5v3l2 1" strokeWidth="1"/></Mini>;
}

export function TopupMark({ kind, size = 26 }: { kind: string; size?: number }) {
  const props = { width: size, height: size, viewBox: '0 0 32 32', className: 'topup-mark', 'aria-hidden': true as const, ...stroke, strokeWidth: 1.5 };
  if (kind === 'dense') return <svg {...props}><path d="m6 10 10-5 10 5-10 5-10-5ZM6 16l10 5 10-5M6 22l10 5 10-5"/><path d="M16 15v12" opacity=".45"/></svg>;
  if (kind === 'open') return <svg {...props}><path d="m16 4 10.4 6v12L16 28 5.6 22V10L16 4Z"/><path d="m16 4 4.7 8.2 5.7 9.8M5.6 10H15l11.4.1M5.6 22l4.7-8.2L16 4M16 28l-4.7-8.2L5.6 10M26.4 22H17L5.6 22M26.4 10l-4.7 8.2L16 28" strokeWidth=".9" opacity=".6"/></svg>;
  if (kind === 'drop') return <svg {...props}><path d="M16 4c4.6 6.8 8 10.2 8 14.7a8 8 0 0 1-16 0C8 14.2 11.4 10.8 16 4Z"/><path d="M12 19a4 4 0 0 0 4 4" opacity=".55"/><path d="M5 26c5 3 17 3 22 0" strokeWidth=".9" opacity=".45"/></svg>;
  if (kind === 'pages') return <svg {...props}><path d="M11 5h15v17M7 8h15v17" opacity=".5"/><rect x="3" y="11" width="15" height="17" rx="1.5"/><path d="M7 17h7m-7 4h5" strokeWidth="1.1"/></svg>;
  if (kind === 'loop') return <svg {...props}><path d="M16 11c-3.8-6.3-12-3.6-12 3 0 8 9.5 9.5 15 1 4.4-6.8 9-4.3 9 1.3 0 6.2-8 9.9-12 3.7"/><path d="m22 7 4 1-1 4" opacity=".6"/><path d="m10 25-4-1 1-4" opacity=".6"/></svg>;
  if (kind === 'start') return <svg {...props}><path d="m4 15 24-10-9.6 23-4.3-10.2L4 15Z"/><path d="m14.1 17.8 7.6-7.6" opacity=".6"/><path d="M5 23v5m-2.5-2.5h5" strokeWidth="1.2"/></svg>;
  return <svg {...props}><path d="M6 10h20v16H6zM6 10l4-5h12l4 5"/><path d="M16 14v8m-4-4h8"/><path d="M6 10h20" opacity=".5"/></svg>;
}

/** Solid, optically balanced emblems; each plan supplies its own tone. */
export function PlanMark({ id, size = 32 }: { id: string; size?: number }) {
  let form: ReactNode;

  if (id === 'yishi') {
    form = <>
      <path d="m16.9 13.8 3.7-6.9a.7.7 0 0 1 1.3.1l6 16.9c.2.5-.2.9-.7.8l-5.4-1.6-4.9-9.3Z" opacity=".58"/>
      <path d="M4.7 25.4c-.5.1-.9-.4-.7-.9l7.5-17.4a.8.8 0 0 1 1.5 0l8.2 17.5c.2.5-.2 1-.7.8l-8.2-3.2-7.6 3.2Z"/>
    </>;
  } else if (id === 'yufeng') {
    form = <>
      <path d="M4.9 11.5c7.3-7.1 13.7 1.3 22.5-6.6-1.8 4.9-5.4 7.5-10.5 7.5-4.3 0-7.7-2.3-12-.9Z" opacity=".58"/>
      <path d="M4 18.8c8.1-8.1 15 1.3 24-7.7-1.4 6-5.4 8.9-11.1 8.4-4.7-.3-8.3-2.4-12.9-.7Z"/>
      <path d="M7 25.4c5.9-5.9 11.3.3 17.7-5.7-1.6 4.7-4.6 6.8-8.8 6.3-3.2-.3-5.7-1.7-8.9-.6Z"/>
    </>;
  } else if (id === 'lingxu') {
    form = <>
      <path d="M4 16c0-5.2 5.4-9.5 12-9.5S28 10.8 28 16h-3.5c0-3.5-3.8-6.3-8.5-6.3S7.5 12.5 7.5 16H4Z" transform="rotate(-35 16 16)"/>
      <path d="M28 16c0 5.2-5.4 9.5-12 9.5S4 21.2 4 16h3.5c0 3.5 3.8 6.3 8.5 6.3s8.5-2.8 8.5-6.3H28Z" transform="rotate(-35 16 16)" opacity=".58"/>
    </>;
  } else if (id === 'yuhua') {
    form = <>
      <path d="M16 4c-3.3 5.3-3.5 11.3 0 17.9C19.5 15.3 19.3 9.3 16 4Z"/>
      <path d="M4 10.8c6.6 2.1 9.8 7.4 10.3 16.5C7.9 24.7 4.3 19.1 4 10.8Z"/>
      <path d="M28 10.8c-6.6 2.1-9.8 7.4-10.3 16.5 6.4-2.6 10-8.2 10.3-16.5Z" opacity=".58"/>
    </>;
  } else {
    form = <>
      <path d="M16 4C13 9 7 14.5 7 19a9 9 0 0 0 18 0C25 14.5 19 9 16 4Zm1.2 12.6c2.8 2 5 3.8 5 5.4a7.1 7.1 0 0 1-5 4v-9.4Z" fillRule="evenodd"/>
      <path d="M17.2 16.6c2.8 2 5 3.8 5 5.4a7.1 7.1 0 0 1-5 4v-9.4Z" opacity=".58"/>
    </>;
  }

  return <svg width={size} height={size} viewBox="0 0 32 32" className="plan-mark" aria-hidden="true" fill="currentColor" stroke="none">
    {form}
  </svg>;
}
