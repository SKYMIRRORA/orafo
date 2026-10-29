import React from 'react';
import {createRoot} from 'react-dom/client';
import {StoryStateLauncher} from '../web/components/canvas/story-state';
import {activateSessionScope} from '../web/lib/orafo/session-scope';
import {api} from '../web/lib/orafo/http';
const config=(window as unknown as {__STORY_STATE_TEST__:any}).__STORY_STATE_TEST__;
activateSessionScope(config.session);api.setCsrf(config.session.csrfToken);
createRoot(document.getElementById('root')!).render(<StoryStateLauncher {...config.scope} draftScope={[config.session.workspace.id,config.session.user.id,config.scope.projectId,config.scope.branchId,config.scope.entityId]} beforeSave={async()=>{}}/>);
