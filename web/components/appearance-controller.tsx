import {useEffect} from 'react';
import {readAuthoring} from '@/lib/orafo/account-authoring';
export const APPEARANCE_EVENT='orafo:appearance-preview';
export function appearanceKey(scope:string){return 'orafo:appearance:v1:'+scope;}
export function previewAppearance(scope:string,theme:'dark'|'light'){
 document.documentElement.dataset.theme=theme;document.documentElement.classList.toggle('dark',theme==='dark');
 try{localStorage.setItem(appearanceKey(scope),theme)}catch{/* Server save remains a separate explicit action. */}
 window.dispatchEvent(new CustomEvent(APPEARANCE_EVENT,{detail:{scope,theme}}));
}
export function AppearanceController({scope}:{scope:string}){
 useEffect(()=>{let alive=true,previewSequence=0;const refresh=()=>{let theme='dark';try{theme=localStorage.getItem(appearanceKey(scope))==='light'?'light':'dark'}catch{}document.documentElement.dataset.theme=theme;document.documentElement.classList.toggle('dark',theme==='dark')};const preview=(event:Event)=>{if((event as CustomEvent<{scope:string}>).detail?.scope===scope)previewSequence++};refresh();window.addEventListener('storage',refresh);window.addEventListener(APPEARANCE_EVENT,preview);const sequence=previewSequence;void readAuthoring().then(doc=>{if(alive&&previewSequence===sequence)previewAppearance(scope,doc.preferences.theme)},()=>{/* The saved browser appearance remains available while the server is offline. */});return()=>{alive=false;window.removeEventListener('storage',refresh);window.removeEventListener(APPEARANCE_EVENT,preview)}},[scope]);return null;
}
