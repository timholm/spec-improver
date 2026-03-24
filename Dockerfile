FROM golang:1.22-alpine AS build

RUN apk add --no-cache gcc musl-dev sqlite-dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /bin/spec-improver .

FROM alpine:3.20

RUN apk add --no-cache ca-certificates sqlite-libs

COPY --from=build /bin/spec-improver /usr/local/bin/spec-improver

RUN mkdir -p /data
ENV SQLITE_PATH=/data/spec-improver.db

EXPOSE 8092

ENTRYPOINT ["spec-improver"]
CMD ["serve"]
