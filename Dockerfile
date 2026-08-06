FROM golang:1.21-alpine AS build
WORKDIR /src
COPY . .
RUN go build -o /snippetbox .

FROM alpine:latest
COPY --from=build /snippetbox /usr/local/bin/snippetbox
ENTRYPOINT ["snippetbox"]
