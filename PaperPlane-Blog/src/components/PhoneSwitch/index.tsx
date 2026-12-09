import GlassButton from '../GlassButton';

interface Props {
    className: string;
    isDark: boolean;
    disabled: boolean;
    tabIndex: number;
    onThemeChange: (control: HTMLElement) => void;
}

export default function PhoneSwitch({className, isDark, disabled, tabIndex, onThemeChange}: Props) {
    return (
        <GlassButton material="clear" className={className} tabIndex={tabIndex} disabled={disabled}
                     aria-label="深色模式" aria-pressed={isDark} onClick={event => onThemeChange(event.currentTarget)}>
            <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                <path className="phoneSwitchMoon" d="M20.9 14.2A9 9 0 0 1 9.8 3.1a9 9 0 1 0 11.1 11.1Z"/>
                <g className="phoneSwitchSun">
                    <circle cx="12" cy="12" r="4"/>
                    <path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5"/>
                </g>
            </svg>
        </GlassButton>
    );
}
