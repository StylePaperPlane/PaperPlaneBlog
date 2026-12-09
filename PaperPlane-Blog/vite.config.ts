import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';
import { chunkSplitPlugin } from 'vite-plugin-chunk-split';
import compressionPlugin from 'vite-plugin-compression';
import { visualizer } from 'rollup-plugin-visualizer';
import {secureWorkerPlugin} from './scripts/secure-worker-plugin';

const compressedAssetPattern = /\.(js|mjs|json|css|html)$/i;

const manualChunks = {
    'react-vendor': [/node_modules\/(?:react|react-dom)\//],
    'router-vendor': [/node_modules\/react-router-dom\//],
    'redux-vendor': [/node_modules\/(?:@reduxjs\/toolkit|react-redux)\//],
    'antd-vendor': [/node_modules\/(?:antd|@ant-design\/icons)\//],
    'mui-vendor': [/node_modules\/(?:@mui\/material|@mui\/icons-material|@emotion\/react|@emotion\/styled)\//],
    'charts-vendor': [/node_modules\/(?:@ant-design\/charts|@ant-design\/plots)\//],
    'markdown-vendor': [
        /node_modules\/(?:@bytemd|bytemd)\//,
        /node_modules\/github-markdown-css\//,
        /node_modules\/katex\//,
        /node_modules\/react-markdown\//,
        /node_modules\/react-syntax-highlighter\//,
        /node_modules\/(?:rehype-katex|rehype-raw|remark-gfm|remark-math|remark-toc)\//,
    ],
    'motion-vendor': [/node_modules\/(?:framer-motion|gsap)\//],
    'utility-vendor': [/node_modules\/(?:axios|dayjs|lodash|typed\.js)\//],
};

export default defineConfig(({command, mode}) => {
    const env = loadEnv(mode, '.', '');
    const mediaProxy = env.MEDIA_DEV_PROXY ?? 'http://127.0.0.1:8090';
    const loginSiteKey = env.VITE_LOGIN_TURNSTILE_SITE_KEY?.trim();
    const mediaSiteKey = env.VITE_MEDIA_TURNSTILE_SITE_KEY?.trim();
    if (command === 'build' && mode === 'production' && (!loginSiteKey || !mediaSiteKey || /^[123]x/.test(loginSiteKey) || /^[123]x/.test(mediaSiteKey))) {
        throw new Error('Production build requires real login and media Turnstile site keys');
    }
    return {
    base: '/',
    plugins: [
        secureWorkerPlugin(),
        react(),
        chunkSplitPlugin({
            customSplitting: manualChunks,
        }),
        compressionPlugin({
            algorithm: 'gzip',
            ext: '.gz',
            filter: compressedAssetPattern,
            threshold: 1025,
            verbose: false,
            deleteOriginFile: false,
        }),
    ],
    server: {
        headers: {
            'Service-Worker-Allowed': '/',
        },
        proxy: {
            '/api/v2': {target: env.CORE_DEV_PROXY ?? 'http://127.0.0.1:8080', changeOrigin: true},
            '/v2': {target: mediaProxy, changeOrigin: true},
            '^/assets/[a-f0-9]{64}\\.(json|pp2|init)$': {target: mediaProxy, changeOrigin: true},
            '/uploads': {
                target: 'http://127.0.0.1:8080',
                changeOrigin: true,
            },
        },
    },

    build: {
        cssCodeSplit: true,
        terserOptions: {
            compress: {
                drop_console: true, // 生产环境下去除console
                drop_debugger: true, // 生产环境下去除debugger
            }
        },
        assetsDir: 'assets', // 指定生成静态资源的存放路径,相对于outDir
        assetsInlineLimit: 4096,// 小于此阈值的导入或引用资源将内联为 base64 编码，以避免额外的 http 请求。
        sourcemap: false, // 是否生成map文件
        reportCompressedSize: true, //  gzip 压缩大小报告。
        rollupOptions: {
            plugins: [
                visualizer({
                    open: false,
                    filename: 'dist/stats.html', // 输出文件的名称
                    gzipSize: true, // 显示gzip后的大小
                    brotliSize: true, // 显示brotli压缩后的大小
                })
            ],
            output: {
                chunkFileNames: 'vendor/[name]-[hash].js',
                entryFileNames: 'js/[name]-[hash].js',
                assetFileNames: '[ext]/[name]-[hash].[ext]',
            },
        }
    },
    };
});
