import './index.css'

interface SwitchProps {
    handleModeSwitch: (control: HTMLElement) => void,
    isDarkMode: boolean
    disabled: boolean
}

const Switch = ({ handleModeSwitch, isDarkMode, disabled }: SwitchProps) => {
    return (
        <button
            type="button"
            className={`themeToggle ${isDarkMode ? 'isDark' : ''}`}
            onClick={event => handleModeSwitch(event.currentTarget)}
            aria-label={isDarkMode ? '切换浅色模式' : '切换深色模式'}
            aria-pressed={isDarkMode}
            disabled={disabled}
        >
            <span className="themeToggle__track">
                <span className="themeToggle__sun" />
                <span className="themeToggle__moon" />
                <span className="themeToggle__thumb" />
            </span>
        </button>
    )
}

export default Switch
