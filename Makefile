.PHONY: generate migrate migrate-down migrate-status run build test test-integration test-kafka-integration lint

generate:
	mkdir -p bin internal/generated
	GOSUMDB=sum.golang.org go build -o bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go
	GOSUMDB=sum.golang.org go build -o bin/protoc-gen-go-grpc google.golang.org/grpc/cmd/protoc-gen-go-grpc
	protoc -I contracts/proto \
		--plugin=protoc-gen-go=./bin/protoc-gen-go \
		--plugin=protoc-gen-go-grpc=./bin/protoc-gen-go-grpc \
		--go_out=internal/generated \
		--go_opt=paths=source_relative \
		--go_opt=Mtrip/v1/trip_service.proto=github.com/sonncat/template/internal/generated/trip/v1 \
		--go_opt=Mpush/v1/push.proto=github.com/sonncat/template/internal/generated/push/v1 \
		--go-grpc_out=internal/generated \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mtrip/v1/trip_service.proto=github.com/sonncat/template/internal/generated/trip/v1 \
		--go-grpc_opt=Mpush/v1/push.proto=github.com/sonncat/template/internal/generated/push/v1 \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto
	GOSUMDB=sum.golang.org go tool oapi-codegen -generate types,chi-server -package api -include-operation-ids createTrip,getTrip,finishTrip,createTripPosition,listTripPositions,health,ready  -o api/api.gen.go contracts/openapi/trip-service.openapi.yaml
	GOSUMDB=sum.golang.org go generate ./internal/usecase/... ./internal/http/trip/... ./internal/http/position/... ./internal/grpc/trip/... ./internal/gateway/push/... ./internal/worker/positions/... ./internal/container/... ./internal/transport/http ./internal/infra/telemetry ./internal/infra/kafka/... ./internal/service/... ./internal/consumer/...

migrate:
	set -a; . ./.env; set +a; GOSUMDB=sum.golang.org go tool goose -dir migrations postgres "$${DATABASE_URL}" up

migrate-down:
	set -a; . ./.env; set +a; GOSUMDB=sum.golang.org go tool goose -dir migrations postgres "$${DATABASE_URL}" down

migrate-status:
	set -a; . ./.env; set +a; GOSUMDB=sum.golang.org go tool goose -dir migrations postgres "$${DATABASE_URL}" status

run:
	set -a; . ./.env.example; . ./.env; set +a; GOSUMDB=sum.golang.org go run ./cmd/trip-service

build:
	GOSUMDB=sum.golang.org go build -o bin/trip-service ./cmd/trip-service

test:
	GOTOOLCHAIN=go1.26.0+auto GOSUMDB=sum.golang.org go test -race -count=2 -coverpkg=./internal/domain/...,./internal/usecase/... -coverprofile=coverage.out ./...
	GOTOOLCHAIN=go1.26.0+auto GOSUMDB=sum.golang.org go tool cover -func=coverage.out

test-integration:
	set -a; . ./.env; set +a; GOSUMDB=sum.golang.org go test -race -count=2 -tags=integration ./internal/repository/...

test-kafka-integration:
	set -a; . ./.env.example; . ./.env; set +a; GOSUMDB=sum.golang.org go test -race -count=2 -tags=integration -run TestKafkaCommandCreatesTripIntegration ./internal/consumer/tripcommands

lint:
	GOSUMDB=sum.golang.org ./bin/golangci-lint run ./...