FROM golang:1.27.4
WORKDIR /app

COPY /backend/go.mod /backend/go.sum ./
RUN go mod download

COPY /backend/*.go /backend/*.sql ./
RUN go build -mod=readonly -o /usr/local/bin/setora-api .
CMD ["/usr/local/bin/setora-api"]
