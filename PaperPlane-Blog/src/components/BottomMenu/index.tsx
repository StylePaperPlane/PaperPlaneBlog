import {useId, useState} from 'react';
import {CloseOutlined, MenuOutlined} from '@ant-design/icons';
import BackTopButton from '../BackTopButton';
import GlassButton from '../GlassButton';
import PhoneSwitch from '../PhoneSwitch';
import './index.sass';

interface Props {
    scrollHeight: number;
    isDark: boolean;
    themeLocked: boolean;
    onThemeChange: (control: HTMLElement) => void;
}

function QuickActions({isDark, themeLocked, onThemeChange}: Omit<Props, 'scrollHeight'>) {
    const [open, setOpen] = useState(false);
    const actionsId = useId();

    return (
        <nav className="bottomMenu" aria-label="快捷操作" data-open={open} data-theme-preview-glass="" onKeyDown={event => {
            if (event.key !== 'Escape' || !open) return;
            setOpen(false);
            event.currentTarget.querySelector<HTMLButtonElement>('.bottomMenuTrigger')?.focus({preventScroll: true});
        }}>
            <GlassButton material="clear" className="bottomMenuTrigger" aria-label={open ? '收起快捷操作' : '展开快捷操作'}
                         aria-expanded={open} aria-controls={actionsId} onClick={() => setOpen(previous => !previous)}>
                {open ? <CloseOutlined aria-hidden="true"/> : <MenuOutlined aria-hidden="true"/>}
            </GlassButton>

            <div className="bottomMenuActions" id={actionsId} aria-hidden={!open}>
                <PhoneSwitch className="bottomMenuTheme" isDark={isDark} disabled={themeLocked} tabIndex={open ? 0 : -1} onThemeChange={onThemeChange}/>
                <BackTopButton className="bottomMenuTop" tabIndex={open ? 0 : -1}/>
            </div>
        </nav>
    );
}

export default function BottomMenu({scrollHeight, ...props}: Props) {
    return scrollHeight > 500 ? <QuickActions {...props}/> : null;
}
