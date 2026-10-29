import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { AssetArtwork } from '@/components/asset-library';
import '@/app/globals.css';

type Media = 'audio' | 'image' | 'video';
type Item = Parameters<typeof AssetArtwork>[0]['item'];
const query = new URLSearchParams(location.search);
const initial = query.get('kind');
const caseId = query.get('case') ?? 'default';
function item(media: Media, identity: 'a' | 'b'): Item {
 const extension = media === 'image' ? 'svg' : 'wav';
 return { id: identity, cardId: identity, key: `${media}-${identity}`, title: `${media}-${identity}`, kind: media === 'image' ? 'reference' : media,
  media, adopted: false, projectId: '11111111-1111-4111-8111-111111111111', projectName: '隔离素材', branchId: '22222222-2222-4222-8222-222222222222',
  url: `/media/${media}-${identity}.${extension}?case=${encodeURIComponent(caseId)}${query.get('always') === '1' ? '&always=1' : ''}` };
}
function Fixture() {
 const [current, setCurrent] = useState(() => item(initial === 'image' || initial === 'video' ? initial : 'audio', 'a'));
 return <main><h1>素材预览原生读取验收</h1><nav aria-label="切换隔离原件"><button type="button" onClick={() => setCurrent(item('audio', 'a'))}>音频 A</button><button type="button" onClick={() => setCurrent(item('audio', 'b'))}>音频 B</button></nav><section aria-label="真实素材预览" data-testid="artwork"><AssetArtwork key={current.key} item={current} large /></section></main>;
}
createRoot(document.getElementById('root')!).render(<Fixture />);
