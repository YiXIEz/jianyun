FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json ./
RUN npm config set registry https://registry.npmmirror.com && npm install --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS go-builder
WORKDIR /src/backend
ENV GOPROXY=https://goproxy.cn,direct
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /jianyun-server ./cmd/server

FROM alpine:3.21
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories \
    && apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /jianyun-server /app/jianyun-server
COPY --from=web-builder /src/web/dist /app/web/dist
ENV PORT=8080
ENV WEB_DIST_DIR=/app/web/dist
ENV DB_DSN=/app/data/jianyun.db
ENV LOCAL_STORAGE_DIR=/app/data/uploads
EXPOSE 8080
CMD ["/app/jianyun-server"]
