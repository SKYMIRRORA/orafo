import React from 'react';
import '../web/app/globals.css';
import { createRoot } from 'react-dom/client';
import ModelManagement from '../web/components/model-management';
import { activateSessionScope } from '../web/lib/orafo/session-scope';
import { modelSaveKey } from '../web/lib/orafo/model-management';
import { calls, pending, session } from './model-search-recovery.fixture-state';

activateSessionScope(session);
const key = modelSaveKey(session.workspace.id, session.user.id);
if (new URLSearchParams(location.search).get('pending') === '1') localStorage.setItem(key, JSON.stringify(pending));
Object.assign(window, { modelManagementFixture: { calls, key } });
createRoot(document.getElementById('root')!).render(<ModelManagement />);
