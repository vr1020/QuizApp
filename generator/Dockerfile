FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /generator .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /generator /generator
ENTRYPOINT ["/generator"]
