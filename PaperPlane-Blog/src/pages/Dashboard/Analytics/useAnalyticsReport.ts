import {useEffect, useState} from 'react';
import {blogRequest} from '../../../features/blog-api/request';
import type {components} from '../../../features/blog-api/schema';

export type AnalyticsReport = components['schemas']['AnalyticsReport'];

export function useAnalyticsReport() {
    const [report, setReport] = useState<AnalyticsReport>();
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState(false);
    const [revision, setRevision] = useState(0);
    useEffect(() => {
        const controller = new AbortController();
        setLoading(true);
        setError(false);
        void blogRequest('getAnalyticsReport', {signal: controller.signal})
            .then(({data}) => {if (!controller.signal.aborted) setReport(data.data);})
            .catch(() => {if (!controller.signal.aborted) setError(true);})
            .finally(() => {if (!controller.signal.aborted) setLoading(false);});
        return () => controller.abort();
    }, [revision]);
    return {report, loading, error, refresh: () => setRevision(value => value + 1)};
}
