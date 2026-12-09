import type {ReactNode} from 'react';
import './dashboardControls.css';

export default function DashboardToolbar({title, actions}: {title: string; actions?: ReactNode}) {
    return <header className="dashboard-toolbar">
        <h2>{title}</h2>
        {actions && <div className="dashboard-toolbar-actions">{actions}</div>}
    </header>;
}
