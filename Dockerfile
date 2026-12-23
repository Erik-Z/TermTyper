# syntax=docker/dockerfile:1

FROM golang:1.27.5-alpine AS build
WORKDIR /src

ARG GIT_SHA=dev

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.Version=$GIT_SHA" -o /out/termtyper ./cmd/ssh-server

FROM alpine:3

RUN adduser -D -H -u 10001 termtyper

WORKDIR /app
COPY --from=build /out/termtyper /app/termtyper

# The sqlite database and the SSH host key live here, so one volume keeps both.
RUN mkdir -p /app/data && chown -R termtyper:termtyper /app
VOLUME ["/app/data"]

USER termtyper
EXPOSE 22222

ENTRYPOINT ["/app/termtyper"]
CMD ["serve", "--host", "network", "-p", "22222", "-k", "/app/data/id_rsa"]
