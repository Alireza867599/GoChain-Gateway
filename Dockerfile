FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /gochain ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /gochain /gochain
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/gochain"]
