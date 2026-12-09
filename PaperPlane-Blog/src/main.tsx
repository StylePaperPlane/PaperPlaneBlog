import ReactDOM from 'react-dom/client'
import './index.css'
import {RouterProvider} from "react-router-dom";
import router from "./router";
import {Provider} from "react-redux";
import store from "./store";
import {SiteAccessGate} from './features/site-access/SiteAccessGate';
import {registerChunkRecovery} from './features/chunk-recovery/registerChunkRecovery';

if (import.meta.env.PROD) registerChunkRecovery();

ReactDOM.createRoot(document.getElementById('root')!).render(
        <Provider store={store}>
            <SiteAccessGate />
            <RouterProvider router={router}>
            </RouterProvider>
        </Provider>
)
