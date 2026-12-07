# syntax=docker/dockerfile:1

FROM node:22-bookworm-slim AS frontend
WORKDIR /src
COPY package.json ./
COPY resources/css ./resources/css
RUN npm run build

FROM golang:1.27-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/public/build ./public/build
RUN CGO_ENABLED=0 go build -o /app-bin/app .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend /app-bin/app ./app
COPY entrypoint.sh ./entrypoint.sh
COPY public ./public
COPY --from=frontend /src/public/build ./public/build
RUN mkdir -p storage && chmod +x ./entrypoint.sh ./app
ENV SERVER_HOST=0.0.0.0
EXPOSE 8000
CMD ["./entrypoint.sh"]
