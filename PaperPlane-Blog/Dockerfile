# 阶段1：构建
FROM node:24.22.0-bookworm-slim as build-stage

# 设置工作目录
WORKDIR /paperplane

# 复制 package.json 和 package-lock.json（如果存在）
COPY package*.json ./

RUN npm ci --no-audit --no-fund

# 复制项目文件到工作目录
COPY . .

# 设置 NODE_OPTIONS 来增加 Node.js 内存限制
ENV NODE_OPTIONS="--max_old_space_size=4096"
ARG VITE_HTTP_BASEURL=""
ENV VITE_HTTP_BASEURL=${VITE_HTTP_BASEURL}
ARG VITE_MEDIA_BASE_URL="https://media.paperplane.codes"
ARG VITE_LOGIN_TURNSTILE_SITE_KEY=""
ARG VITE_MEDIA_TURNSTILE_SITE_KEY=""
ENV VITE_MEDIA_TURNSTILE_SITE_KEY=${VITE_MEDIA_TURNSTILE_SITE_KEY}
ENV VITE_MEDIA_BASE_URL=${VITE_MEDIA_BASE_URL}
ENV VITE_LOGIN_TURNSTILE_SITE_KEY=${VITE_LOGIN_TURNSTILE_SITE_KEY}

# 构建应用
RUN npm run build

# 阶段2：运行
# 使用 Nginx 镜像作为基础来提供前端静态文件服务
FROM nginx:1.30.6-alpine as production-stage
ARG COMMIT_SHA
LABEL org.opencontainers.image.revision=${COMMIT_SHA}

# 设置工作目录
WORKDIR /usr/share/nginx/html

# 从构建阶段拷贝构建出的文件到 Nginx 目录
COPY --from=build-stage /paperplane/dist .

# 可选：如果有自定义的 nginx 配置文件，取消注释下面一行并复制配置文件
COPY nginx.production.conf /etc/nginx/conf.d/default.conf
COPY nginx.go-upstream.conf /etc/nginx/paperplane-go-upstream.conf

# 将环境变量传递到 Nginx 配置文件中
#RUN sed -i 's|$BACK_API|'"$BACK_API"'|g' /etc/nginx/conf.d/default.conf

# 暴露80端口
EXPOSE 80
