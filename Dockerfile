FROM golang:1.23-alpine AS build
ARG SERVICE=gateway
WORKDIR /src
COPY go.mod go.sum ./
# Resolve Go libraries inside the build container.
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -ldflags="-s -w" -o /out/service ./cmd/${SERVICE}

FROM alpine:3.21
RUN addgroup -S app && adduser -S -G app app
USER app
COPY --from=build /out/service /usr/local/bin/service
EXPOSE 8080 8081 9000
ENTRYPOINT ["/usr/local/bin/service"]
