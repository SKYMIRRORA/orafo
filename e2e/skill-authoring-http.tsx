import React from 'react';
import {createRoot} from 'react-dom/client';
import {SkillAuthoringLauncher} from '../web/components/skill-authoring-operations';
import {activateSessionScope} from '../web/lib/orafo/session-scope';
import {api} from '../web/lib/orafo/http';
const config=(window as unknown as {__SKILL_AUTHOR_TEST__:any}).__SKILL_AUTHOR_TEST__;
activateSessionScope(config.session);api.setCsrf(config.session.csrfToken);
createRoot(document.getElementById('root')!).render(<SkillAuthoringLauncher projectId={config.projectId} draftScope={[config.session.workspace.id,config.session.user.id,config.projectId]}/>);
