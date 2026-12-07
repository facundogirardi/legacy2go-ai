# --- build ---
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/legacy2go ./cmd/legacy2go

# --- runtime: imagen mínima, sin shell y con usuario no root ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/legacy2go /legacy2go
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/legacy2go", "serve"]
