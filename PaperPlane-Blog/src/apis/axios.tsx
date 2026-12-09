import axios from "axios";
import getToken from "./getToken.tsx"
import deleteToken from "./deleteToken.tsx";
import {accessFailure, requestAccessVerification, showAccessFailure} from '../features/site-access/controller';
import {isPublicRead, limitPublicReads, waitForReadSlot} from '../features/site-access/publicReads';

export const httpBaseURL = import.meta.env.DEV ? (import.meta.env.VITE_HTTP_BASEURL?.trim() || '') : '';

const isProtectedRoute = () => window.location.pathname.startsWith('/dashboard');

const redirectToLogin = () => {
    deleteToken();
    if (isProtectedRoute()) {
        window.location.replace('/login');
    }
};

const http = axios.create({
    baseURL: httpBaseURL,
    timeout: 5000,
    withCredentials: true,
    adapter: limitPublicReads(config => axios.getAdapter(axios.defaults.adapter)(config)),
})

// 添加请求拦截器
http.interceptors.request.use(
    function (config) {
        const token = getToken();
        if (token) {
            config.headers.Authorization = `Bearer ${token}`;
        }
        return config;
    },
    function (error) {
        return Promise.reject(error);
    }
);

http.interceptors.response.use(
    response => response,
    async error => {
        const status = error.response?.status;
        const failure = accessFailure(error.response?.data);
        const config = error.config;
        if (failure) {
            const read = config && isPublicRead(config);
            if (read && status === 429 && failure.reason === 'reader_concurrency_limited' &&
                failure.retryAfter > 0 && failure.retryAfter <= 2 && !config._readerConcurrencyRetried) {
                config._readerConcurrencyRetried = true;
                await waitForReadSlot(failure.retryAfter, config.signal);
                return http.request(config);
            }
            if (failure.verificationRequired && status === 403 && read && !config._readerRetried) {
                config._readerRetried = true;
                await requestAccessVerification(failure);
                return http.request(config);
            }
            showAccessFailure(failure, status);
            return Promise.reject(error);
        }
        if (status === 401 || status === 403) {
            redirectToLogin();
        }
        return Promise.reject(error);
    }
);


export default http
