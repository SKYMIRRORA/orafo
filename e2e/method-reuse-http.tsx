import React from 'react';
import {createRoot} from 'react-dom/client';
import {MethodReuseCenterLauncher} from '../web/components/method-reuse-center';
import {activateSessionScope} from '../web/lib/orafo/session-scope';
import {api} from '../web/lib/orafo/http';
const config=(window as unknown as {__METHOD_REUSE_TEST__:any}).__METHOD_REUSE_TEST__;
activateSessionScope(config.session);api.setCsrf(config.session.csrfToken);
createRoot(document.getElementById('root')!).render(<MethodReuseCenterLauncher projectId={config.projectId} draftScope={[config.session.workspace.id,config.session.user.id,config.projectId]}/>);
