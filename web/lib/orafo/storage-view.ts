import type {StorageFileFilter} from './storage-space';
export type StorageView={tab:'files'|'uploads';filter:StorageFileFilter;search:string;projectId:string;pages:number;scrollTop:number};
const empty=():StorageView=>({tab:'files',filter:{media:'all',query:'',order:'size'},search:'',projectId:'',pages:1,scrollTop:0});
export function readStorageView(identity:string):StorageView {
 try{const value=JSON.parse(sessionStorage.getItem('orafo.storage.view.'+identity)||'null') as StorageView;if(!value||!['files','uploads'].includes(value.tab)||!value.filter||!['all','image','video','audio','text','other'].includes(value.filter.media)||!['size','newest','name'].includes(value.filter.order)||typeof value.filter.query!=='string'||value.filter.query.length>120||typeof value.search!=='string'||value.search.length>120||typeof value.projectId!=='string'||!Number.isSafeInteger(value.pages)||value.pages<1||value.pages>200||!Number.isFinite(value.scrollTop)||value.scrollTop<0)return empty();return value}catch{return empty()}
}
export function saveStorageView(identity:string,value:StorageView){try{sessionStorage.setItem('orafo.storage.view.'+identity,JSON.stringify({...value,pages:Math.min(200,Math.max(1,value.pages))}))}catch{/* Navigation still works if tab storage is unavailable. */}}
export function storageScrollParent(root:HTMLElement|null){for(let node=root?.parentElement;node;node=node.parentElement)if(/auto|scroll/.test(getComputedStyle(node).overflowY))return node;return document.scrollingElement as HTMLElement|null}
