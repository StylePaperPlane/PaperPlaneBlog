import './pagination.sass';
import GlassButton from '../../components/GlassButton';

type Props = {loading: boolean; error: boolean; hasMore: boolean; onMore: () => void};
export default function LoadMore({loading, error, hasMore, onMore}: Props) {
    if (!loading && !error && !hasMore) return null;
    return <div className="feedPagination" aria-live="polite">
        <GlassButton className="feedMore" onClick={onMore} disabled={loading} aria-busy={loading}>
            {loading ? '加载中…' : error ? '加载失败，点击重试' : 'More'}
        </GlassButton>
    </div>;
}
