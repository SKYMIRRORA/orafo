import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { useCacheScope } from './cache/use-input-draft';
import { cacheScopeKey } from './cache/scope';
import { getSessionScope, onSessionScope } from './session-scope';
import { activateAccountControls, EMPTY_CONTROLS_STATE, type AccountControlsClient } from './account-controls';

const initialized = new WeakSet<AccountControlsClient>();
const subscribeSession = (listener: () => void) => onSessionScope(() => listener());
const noop = () => () => {};
export function useAccountControls() {
 const scope = useCacheScope(), session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
 const key = scope && session.phase === 'active' && session.identity === `${scope.workspaceId}:${scope.actorId}` ? `${cacheScopeKey(scope)}:${session.generation}` : '';
 const [holder,setHolder] = useState<{key:string;client:AccountControlsClient|null}>({key:'',client:null});
 useLayoutEffect(() => { setHolder({ key, client: activateAccountControls(scope) }); }, [key]);
 const client = holder.key === key ? holder.client : null;
 const state = useSyncExternalStore(client?.subscribe ?? noop, client?.snapshot ?? (() => EMPTY_CONTROLS_STATE), () => EMPTY_CONTROLS_STATE);
 const lifetime=useRef({key,epoch:0});if(lifetime.current.key!==key)lifetime.current={key,epoch:lifetime.current.epoch+1};
 useEffect(()=>()=>{lifetime.current.epoch++;},[]);
 const captureCurrent=()=>{const epoch=lifetime.current.epoch;return()=>{if(!client||lifetime.current.key!==key||lifetime.current.epoch!==epoch)throw new Error('原偏好窗口已离开。');client.current();};};
 useEffect(() => { if (!client || initialized.has(client)) return; initialized.add(client); void client.load().catch(() => undefined); }, [client]);
 return { client, state, controls: state.value, scopeKey: key, captureCurrent, retire:()=>{lifetime.current.epoch++;} };
}
