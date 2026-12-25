import {StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {App} from './app';
import {ConfirmDialogProvider} from './components/confirm-dialog';
import {NavigationGuardProvider} from './components/navigation-guard';
import {suppressNativeContextMenu} from './utils/webview-shell';
import {applyTheme, readTheme} from './theme';
import './styles.css';
import './features/timeline/inspector-workflow.css';
import './features/timeline/editing-workspace.css';
import './production-flow.css';

applyTheme(readTheme());
window.HiMindView?.begin('正在恢复创作工作区…');

// The workbench owns its menus. Do not leak WebView2's native page menu.
suppressNativeContextMenu(document);

const container = document.getElementById('root');
if (!container) throw new Error('missing #root');

createRoot(container).render(
  <StrictMode>
    <ConfirmDialogProvider>
      <NavigationGuardProvider><App /></NavigationGuardProvider>
    </ConfirmDialogProvider>
  </StrictMode>,
);
