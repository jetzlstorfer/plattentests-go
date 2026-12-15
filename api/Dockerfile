FROM golang:1.27.5-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/plattentests-api ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /out/plattentests-api /usr/local/bin/plattentests-api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/plattentests-api"]
