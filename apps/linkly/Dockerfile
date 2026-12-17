# syntax=docker/dockerfile:1
# Build on the runner's native platform and cross-compile, so multi-arch images
# need no QEMU emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/linkly .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/linkly /linkly
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/linkly"]
