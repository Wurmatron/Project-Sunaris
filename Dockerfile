FROM golang:1.25-alpine AS build
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o bot .

FROM alpine
COPY --from=build /build/bot /bin/bot
ENTRYPOINT ["/bin/bot"]