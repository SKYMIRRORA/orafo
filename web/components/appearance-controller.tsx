import {useEffect} from 'react';
import {useAccountControls} from '@/lib/orafo/use-account-controls';
export const APPEARANCE_EVENT='orafo:appearance-preview';
export function appearanceKey(scope:string){return 'orafo:appearance:v1:'+scope;}
export function previewAppearance(scope:string,theme:'dark'|'light'){
 document.documentElement.dataset.theme=theme;document.documentElement.classList.toggle('dark',theme==='dark');
 try{localStorage.setItem(appearanceKey(scope),theme)}catch{/* Server save remains a separate explicit action. */}
 window.dispatchEvent(new CustomEvent(APPEARANCE_EVENT,{detail:{scope,theme}}));
}
export function AppearanceController({scope}:{scope:string}){
 const {controls}=useAccountControls();
 // Account preferences are authoritative. Retained authoring drafts do not apply a theme.
 useEffect(()=>{document.documentElement.dataset.theme=controls.appearance;document.documentElement.dataset.appearance=controls.appearance;document.documentElement.classList.toggle('dark',controls.appearance==='dark')},[scope,controls.appearance]);
 return null;
}
