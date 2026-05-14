module github.com/fdi-iiot/services/ingestion

go 1.22

require (
	github.com/eclipse/paho.golang v0.21.0
	github.com/fdi-iiot/services/common v0.0.0
	github.com/jackc/pgx/v5 v5.5.5
	github.com/prometheus/client_golang v1.19.0
	github.com/rs/zerolog v1.32.0
)

replace github.com/fdi-iiot/services/common => ../common
