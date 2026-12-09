import {UpOutlined} from '@ant-design/icons';
import GlassButton from '../GlassButton';
import scrollToTop from '../../utils/scrollToTop';

export default function BackTopButton({className, tabIndex}: {className: string; tabIndex: number}) {
    return <GlassButton material="clear" className={className} tabIndex={tabIndex} aria-label="返回顶部" onClick={scrollToTop}>
        <UpOutlined aria-hidden="true"/>
    </GlassButton>;
}
