FROM --platform=$BUILDPLATFORM golang:1.24.6-bookworm AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOTOOLCHAIN=local go build -trimpath -ldflags="-s -w" -o /out/orbital-delivery-command ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/orbital-delivery-command /app/orbital-delivery-command
USER nonroot:nonroot
EXPOSE 8080
ENV ORBITAL_ADDRESS=:8080 ORBITAL_DATABASE_PATH=/tmp/orbital.db
ENTRYPOINT ["/app/orbital-delivery-command"]
