FROM golang:1.25-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/context7-proxy ./cmd/context7-proxy

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/context7-proxy /context7-proxy

ENV HOST=0.0.0.0
ENV PORT=3000

EXPOSE 3000

ENTRYPOINT ["/context7-proxy"]
