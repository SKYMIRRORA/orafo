"use client";

import { useState, type ImgHTMLAttributes } from 'react';
import './resilient-image.css';

/** Keep the surrounding card usable when a saved preview can no longer load. */
export function ResilientImage({ src, alt = '', onError, ...props }: ImgHTMLAttributes<HTMLImageElement>) {
 const [failed, setFailed] = useState<ImgHTMLAttributes<HTMLImageElement>['src']>();
 if (!src || failed === src) return <span className="resilient-image-fallback" role={alt ? 'img' : undefined} aria-label={alt ? `${alt}，预览暂不可用` : undefined}>预览暂不可用</span>;
 return <img {...props} src={src} alt={alt} onError={event => { setFailed(src); onError?.(event); }} />;
}
