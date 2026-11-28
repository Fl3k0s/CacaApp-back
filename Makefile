.DEFAULT_GOAL := help

COMPOSE := docker compose
COMPOSE_PROD := docker compose -f docker-compose.prod.yml
API_SERVICE := api
DB_SERVICE := postgres
DB_USER := cacapp
DB_NAME := cacapp
API_URL := http://localhost:8080

.PHONY: help \
	up up-fg start stop restart down down-v reset \
	build-docker rebuild rebuild-api \
	prod-up prod-down prod-logs prod-rebuild-api prod-ps \
	ps logs logs-api logs-db health \
	db-up db-shell db-migrate \
	docker-clean docker-up docker-down \
	run build test vet tidy migrate-up

##@ Ayuda

help: ## Muestra todos los comandos disponibles
	@awk 'BEGIN {FS = ":.*##"; printf "\nUso:\n  make \033[36m<comando>\033[0m\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Docker (Ciclo de vida)

up: ## Construye y levanta API + PostgreSQL en segundo plano
	$(COMPOSE) up -d --build

up-fg: ## Construye y levanta API + PostgreSQL en primer plano (con logs)
	$(COMPOSE) up --build

start: ## Arranca los contenedores sin reconstruir imágenes
	$(COMPOSE) up -d

stop: ## Detiene los contenedores sin eliminarlos
	$(COMPOSE) stop

restart: ## Reinicia todos los contenedores
	$(COMPOSE) restart

down: ## Detiene y elimina contenedores y red (mantiene datos de PostgreSQL)
	$(COMPOSE) down

down-v: ## Detiene y elimina contenedores, red y volúmenes de BD (borra datos)
	$(COMPOSE) down -v

reset: ## Borra volúmenes de BD y vuelve a levantar todo limpio desde cero
	$(COMPOSE) down -v
	$(COMPOSE) up -d --build

build-docker: ## Construye las imágenes Docker
	$(COMPOSE) build

rebuild: ## Reconstruye todas las imágenes sin caché y levanta el stack
	$(COMPOSE) build --no-cache
	$(COMPOSE) up -d

rebuild-api: ## Reconstruye y reinicia solo el contenedor de la API (sin tocar la BD)
	$(COMPOSE) up -d --build --no-deps $(API_SERVICE)

docker-clean: ## Elimina contenedores, volúmenes e imágenes locales de Compose
	$(COMPOSE) down -v --rmi local

##@ Docker Producción (cacaapp.flekos.es)

prod-up: ## Construye y levanta el stack de producción (docker-compose.prod.yml)
	$(COMPOSE_PROD) up -d --build

prod-down: ## Detiene el stack de producción (mantiene datos de PostgreSQL)
	$(COMPOSE_PROD) down

prod-rebuild-api: ## Reconstruye y reinicia solo la API en producción
	$(COMPOSE_PROD) up -d --build --no-deps $(API_SERVICE)

prod-logs: ## Sigue los logs del stack de producción
	$(COMPOSE_PROD) logs -f

prod-ps: ## Muestra el estado de los contenedores de producción
	$(COMPOSE_PROD) ps

##@ Docker (Logs, Estado y Salud)

ps: ## Muestra el estado de los contenedores
	$(COMPOSE) ps

logs: ## Sigue los logs de todos los servicios
	$(COMPOSE) logs -f

logs-api: ## Sigue solo los logs de la API
	$(COMPOSE) logs -f $(API_SERVICE)

logs-db: ## Sigue solo los logs de PostgreSQL
	$(COMPOSE) logs -f $(DB_SERVICE)

health: ## Comprueba el endpoint /health de la API
	@curl -fsS $(API_URL)/health && echo ""

##@ Base de Datos (PostgreSQL en Docker)

db-up: ## Levanta únicamente PostgreSQL (ideal para correr la API en local)
	$(COMPOSE) up -d $(DB_SERVICE)

db-shell: ## Abre una sesión interactiva de psql en PostgreSQL
	$(COMPOSE) exec $(DB_SERVICE) psql -U $(DB_USER) -d $(DB_NAME)

db-migrate: ## Ejecuta únicamente las migraciones usando el contenedor de la API
	$(COMPOSE) run --rm $(API_SERVICE) -migrate-only

##@ Desarrollo Local (Go)

run: ## Ejecuta la API en local (requiere PostgreSQL activo, ej. make db-up)
	go run ./cmd/api

build: ## Compila el binario de la API en bin/api
	go build -o bin/api ./cmd/api

test: ## Ejecuta los tests unitarios con detector de race conditions
	go test -v -race ./...

vet: ## Ejecuta análisis estático go vet
	go vet ./...

tidy: ## Limpia y sincroniza go.mod y go.sum
	go mod tidy

migrate-up: ## Ejecuta las migraciones SQL en local
	go run ./cmd/api -migrate-only

# Alias retrocompatibles
docker-up: up
docker-down: down-v
