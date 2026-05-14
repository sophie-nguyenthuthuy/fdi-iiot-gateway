module github.com/fdi-iiot/services/api

go 1.22

require (
	github.com/coreos/go-oidc/v3 v3.10.0
	github.com/fdi-iiot/services/common v0.0.0
	github.com/go-chi/chi/v5 v5.0.12
	github.com/go-chi/cors v1.2.1
	github.com/jackc/pgx/v5 v5.5.5
	github.com/prometheus/client_golang v1.19.0
	github.com/rs/zerolog v1.32.0
	golang.org/x/oauth2 v0.18.0
)

replace github.com/fdi-iiot/services/common => ../common
