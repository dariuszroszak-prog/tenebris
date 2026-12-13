FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tenebris-api ./cmd/tenebris-api

FROM alpine:3.21

RUN apk add --no-cache ca-certificates
COPY --from=build /out/tenebris-api /usr/local/bin/tenebris-api
USER nobody
EXPOSE 8080
ENTRYPOINT ["tenebris-api"]
