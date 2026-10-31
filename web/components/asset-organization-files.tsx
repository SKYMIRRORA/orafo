import { useEffect, useMemo, useRef, useState } from 'react';
import { FolderInput, Trash2 } from 'lucide-react';
import type { MetadataValues } from '@/lib/orafo/asset-management';
import type { StorageFile } from '@/lib/orafo/storage-space';
import { selectAllControlState, selectAllIsChecked, selectAllIsIndeterminate } from '@/lib/orafo/select-all-honesty';

export type OrganizationFile = StorageFile & { metadata?: MetadataValues & { assetId: string; revision: number } };
const pageSize = 50;
const batchLimit = 2000;

export function AssetOrganizationFiles({ files, selected, disabled, writable, onSelected, onDetail, onReuse, onTrash }: {
 files: OrganizationFile[];
 selected: string[];
 disabled: boolean;
 writable: boolean;
 onSelected: (ids: string[]) => void;
 onDetail: (file: OrganizationFile) => void;
 onReuse: (file: OrganizationFile) => void;
 onTrash: (file: OrganizationFile) => void;
}) {
 const [query, setQuery] = useState('');
 const [sort, setSort] = useState('original');
 const [page, setPage] = useState(0);
 const selectedSet = useMemo(() => new Set(selected), [selected]);
 const matching = useMemo(() => {
  const term = query.trim().toLocaleLowerCase();
  const rows = files.filter(file => !term || [file.name, file.metadata?.displayName ?? '', file.metadata?.purpose ?? '', ...(file.metadata?.tags ?? [])].some(name => name.toLocaleLowerCase().includes(term)));
  if (sort !== 'original') rows.sort((a, b) => {
   const order = (a.metadata?.displayName || a.name).localeCompare(b.metadata?.displayName || b.name, 'zh-CN', { numeric: true }) || a.id.localeCompare(b.id);
   return sort === 'name-desc' ? -order : order;
  });
  return rows;
 }, [files, query, sort]);
 const pages = Math.max(1, Math.ceil(matching.length / pageSize));
 const currentPage = Math.min(page, pages - 1);
 const visible = matching.slice(currentPage * pageSize, (currentPage + 1) * pageSize);
 const pageIds = visible.map(file => file.id);
 const pageIdSet = new Set(pageIds);
 const pageSelected = pageIds.filter(id => selectedSet.has(id)).length;
 const hiddenSelected = selected.length - matching.filter(file => selectedSet.has(file.id)).length;
 const selectAllState = selectAllControlState(pageIds, selectedSet);
 const allPageSelected = selectAllIsChecked(selectAllState);
 const canSelectPage = selected.length + visible.length - pageSelected <= batchLimit;
 const checkbox = useRef<HTMLInputElement>(null);
 useEffect(() => { if (checkbox.current) checkbox.current.indeterminate = selectAllIsIndeterminate(selectAllState); }, [selectAllState]);
 const changeQuery = (value: string) => { setQuery(value); setPage(0); };
 return <div className="asset-organization-browser">
  <div className="asset-organization-filters">
   <label>查找原件<input type="search" aria-label="查找原件名称" placeholder="显示名称、原文件名、标签或用途" value={query} disabled={disabled} onChange={event => changeQuery(event.target.value)} /></label>
   <label>排序<select aria-label="原件排序" value={sort} disabled={disabled} onChange={event => { setSort(event.target.value); setPage(0); }}><option value="original">原件顺序</option><option value="name-asc">名称正序</option><option value="name-desc">名称倒序</option></select></label>
   {!!selected.length && <button type="button" disabled={disabled || !writable} onClick={() => onSelected([])}>清除选择</button>}
  </div>
  <p id="asset-organization-selection" className="asset-organization-selection" role="status">匹配 {matching.length} / {files.length} 份原件，已选择 {selected.length} 份{hiddenSelected > 0 ? `（其中 ${hiddenSelected} 份不在当前搜索结果中）` : ''}。每批最多 {batchLimit} 份；搜索、排序和翻页保留选择，全选仅包含本页。</p>
  {matching.length ? <div className="asset-management-files">
   <div className="asset-management-list-heading"><label><input ref={checkbox} type="checkbox" aria-label="选择本页原件" aria-describedby="asset-organization-selection" disabled={disabled || !writable || (!allPageSelected && !canSelectPage)} checked={allPageSelected} onChange={event => onSelected(event.target.checked ? [...selected, ...visible.filter(file => !selectedSet.has(file.id)).map(file => file.id)] : selected.filter(id => !pageIdSet.has(id)))} />显示名称 / 原文件名</label><span>操作</span></div>
   {visible.map(file => <div className="asset-management-row" key={file.id}>
    <label><input type="checkbox" aria-label={`选择 ${file.name}`} aria-describedby="asset-organization-selection" disabled={disabled || !writable || (!selectedSet.has(file.id) && selected.length >= batchLimit)} checked={selectedSet.has(file.id)} onChange={event => onSelected(event.target.checked ? [...selected, file.id] : selected.filter(id => id !== file.id))} /><span><strong>{file.metadata?.displayName || file.name}</strong><small>{file.name}</small>{!!file.metadata?.tags?.length && <em>{file.metadata.tags.join(' · ')}</em>}{file.metadata?.purpose && <small>{file.metadata.purpose}</small>}</span></label>
    <div><button type="button" onClick={() => onDetail(file)}>详情</button>{writable && <><button type="button" disabled={disabled} onClick={() => onReuse(file)} aria-label={`复用 ${file.name}`}><FolderInput size={15} /><span>复用</span></button><button type="button" disabled={disabled} onClick={() => onTrash(file)} aria-label={`移入回收站 ${file.name}`}><Trash2 size={15} /></button></>}</div>
   </div>)}
  </div> : <div className="asset-management-empty"><h2>没有匹配的原件</h2><p>当前搜索核对本项目已读取的显示名称、原文件名、标签和用途。</p><button type="button" disabled={disabled} onClick={() => changeQuery('')}>清除原件搜索</button></div>}
  <nav className="asset-organization-pagination" aria-label="原件列表分页"><button type="button" disabled={disabled || currentPage === 0} onClick={() => setPage(currentPage - 1)}>上一页原件</button><span>第 {currentPage + 1} / {pages} 页 · 每页 {pageSize} 份</span><button type="button" disabled={disabled || currentPage + 1 >= pages} onClick={() => setPage(currentPage + 1)}>下一页原件</button></nav>
 </div>;
}
