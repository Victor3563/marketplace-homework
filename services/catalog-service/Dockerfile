# syntax=docker/dockerfile:1

FROM golang:1.24-alpine AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . ./
RUN go generate ./...
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /bin/app ./

FROM alpine:3.20
RUN adduser -D -H -s /sbin/nologin appuser
WORKDIR /app
COPY --from=build /bin/app /app/app
USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/app"]
