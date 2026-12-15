FROM golang:1.27.5-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/plattentests-worker ./cmd/worker

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/plattentests-worker /usr/local/bin/plattentests-worker
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/plattentests-worker"]
