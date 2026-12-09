import {blogRequest} from '../blog-api/request';

export function recordSiteVisit() {
    void blogRequest('recordAnalyticsVisit').catch(() => undefined);
}

export function recordMusicPlay(leaseId: string) {
    void blogRequest('recordMusicPlay', {body: {leaseId}}).catch(() => undefined);
}
