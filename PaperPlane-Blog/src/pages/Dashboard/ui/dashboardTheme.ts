import type {ThemeConfig} from 'antd';

export const dashboardTheme: ThemeConfig = {
    token: {
        colorPrimary: '#19718b',
        colorInfo: '#19718b',
        colorError: '#b4233a',
        colorText: '#182536',
        colorBorder: '#dbe5ec',
        borderRadius: 7,
        controlHeight: 34,
        fontFamily: 'inherit',
    },
    components: {Button: {defaultShadow: 'none', primaryShadow: 'none', dangerShadow: 'none', fontWeight: 600}},
};
