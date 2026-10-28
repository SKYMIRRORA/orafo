import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { CreativeMediaPreview, CreativeVideoComparison, sameOriginReviewUrl } from '@/components/creative-media-review';

describe('authorized original-media review', () => {
 it('allows current-site media only, including exact local asset paths', () => {
  expect(sameOriginReviewUrl('/api/v1/assets/a/file','https://studio.example')).toBe('https://studio.example/api/v1/assets/a/file');
  for (const url of ['https://other.example/movie.mp4','//other.example/movie.mp4','javascript:alert(1)','data:video/mp4;base64,AA','blob:https://studio.example/id']) expect(sameOriginReviewUrl(url,'https://studio.example')).toBeNull();
 });
 it('shows unknown metadata honestly and keeps the full original identifier visible', () => {
  const html=renderToStaticMarkup(createElement(CreativeMediaPreview,{asset:{id:'original-id',name:'同名原片'},kind:'video',label:'选中原视频预览'}));
  expect(html).toContain('original-id');expect(html).toContain('同名原片');expect(html).toContain('尺寸未记录');expect(html).toContain('时长未记录');expect(html).not.toContain('autoplay');
 });
 it('has two separate originals/candidate players and does not render an off-site candidate URL', () => {
  const html=renderToStaticMarkup(createElement(CreativeVideoComparison,{originalUrl:'/api/v1/assets/a/file',candidateUrl:'https://outside.example/result.mp4',originalId:'source-a',candidateId:'candidate-b'}));
  expect(html).toContain('source-a');expect(html).toContain('candidate-b');expect(html).toContain('该地址不在当前站点');expect(html).not.toContain('src="https://outside.example');expect(html).not.toContain('autoplay');
 });
});
