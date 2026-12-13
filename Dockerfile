# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/eurovision-scraper ./cmd/eurovision-scraper

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/eurovision-scraper /usr/local/bin/eurovision-scraper
WORKDIR /work
# Output goes to /work/data and the article cache to /work/.cache; mount
# /work to keep both between runs.
ENV XDG_CACHE_HOME=/work/.cache
ENTRYPOINT ["eurovision-scraper"]
CMD ["scrape", "-out", "/work/data"]
