# Servidor do jogo BingeDeck: binário Go estático numa imagem distroless,
# sem shell, rodando sem root. Mesma imagem para casa, Cloudflare, AWS ou GCP.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/bingedeck ./cmd/bingedeck

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/bingedeck /bingedeck
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/bingedeck", "healthcheck"]
ENTRYPOINT ["/bingedeck"]
CMD ["serve"]
