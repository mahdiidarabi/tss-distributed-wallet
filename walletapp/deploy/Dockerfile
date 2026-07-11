FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/node ./cmd/node

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /out/node /usr/local/bin/node
ENTRYPOINT ["/usr/local/bin/node"]
