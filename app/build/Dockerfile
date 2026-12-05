# 本番用イメージ。ビルドのコンテキストは app/ にする。
#   docker build --platform linux/amd64 -f app/build/Dockerfile app
# 本番 (AWS Fargate) は x86 のため linux/amd64 を指定する。省略するとビルドを実行する機械の CPU 向けになる。
# ビルド用ステージで静的バイナリを作り、実行用ステージにはそのバイナリだけを置く。

# ---- ビルド用ステージ ----
# ビルドを実行する機械の CPU で動かし、TARGETOS・TARGETARCH 向けにクロスコンパイルする。
FROM --platform=$BUILDPLATFORM golang:1.27 AS build

WORKDIR /src

# 依存の取得を先に行い、ソースだけを変えたときは取得のキャッシュを使う。
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# BuildKit が --platform (省略時はビルドを実行する機械の CPU) から値を入れる。
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/bot .

# ---- 実行用ステージ ----
# 版はタグで固定する。CA 証明書は alpine の ca-certificates-bundle に含まれる。
FROM alpine:3.25.0

# root で動かさない。UID・GID 10001 の専用ユーザーを作る。
RUN addgroup -S -g 10001 bot \
    && adduser -S -D -H -u 10001 -G bot bot

COPY --from=build /out/bot /usr/local/bin/bot

USER 10001:10001

# 停止は既定の SIGTERM で、main.go が Discord から切断して終わる。
# HTTP を受けないため、EXPOSE と HEALTHCHECK は置かない。
ENTRYPOINT ["/usr/local/bin/bot"]
