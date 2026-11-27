# Cacapp Backend API (Go + PostgreSQL)

API REST completa en Go para el MVP de **Cacapp**, construida con arquitectura limpia por capas, PostgreSQL (`pgx/v5`), Argon2id, JWT con refresh tokens revocables y especificación OpenAPI 3.0.

## Arquitectura del Proyecto

```text
.
├── cmd/api/main.go               # Entrypoint, wiring y graceful shutdown
├── docs/
│   ├── embed.go                  # Embed del contrato OpenAPI en el binario
│   ├── openapi.yaml              # Especificación OpenAPI 3.0.3 (servida en GET /openapi.yaml)
│   └── requests.http             # Colección HTTP lista para Android Studio / IntelliJ / VS Code
├── internal/
│   ├── config/                   # Configuración por variables de entorno
│   ├── database/                 # Pool pgx/v5 + ejecutor de migraciones golang-migrate
│   ├── handler/                  # Handlers HTTP (chi), middlewares (Auth, Guest, Rate Limit)
│   ├── model/                    # Entidades de dominio, DTOs y errores tipados
│   ├── repository/               # Acceso a PostgreSQL y transacciones atómicas
│   └── service/                  # Lógica de negocio, Argon2id, JWT y sanitización
├── migrations/
│   ├── 000001_init.up.sql        # Esquema inicial exacto de Cacapp
│   ├── 000001_init.down.sql
│   ├── 000002_seed_prompts.up.sql # Preguntas embarazosas iniciales (POOP y SEX)
│   ├── 000002_seed_prompts.down.sql
│   └── embed.go
├── Dockerfile
├── docker-compose.yml
├── Makefile
└── .env.example
```

## Inicio Rápido

### Con Docker Compose (recomendado)
```bash
docker compose up --build
```
La API quedará disponible en `http://localhost:8080`, aplicando automáticamente las migraciones iniciales y los prompts semilla:
- Health check: `GET http://localhost:8080/health`
- OpenAPI 3.0: `GET http://localhost:8080/openapi.yaml`
- Base URL: `http://localhost:8080/api/v1`

### En local (Go + PostgreSQL)
```bash
cp .env.example .env
# Ajusta DATABASE_URL y JWT_SECRET en tu entorno
make run
```

Para ejecutar únicamente las migraciones:
```bash
make migrate-up
```

## Seguridad y Garantías Clave
- **Argon2id** (`m=64MiB, t=3, p=2`) con salt aleatorio de 16 bytes y comparación en tiempo constante.
- **JWT HS256**: `access_token` (15 min por defecto) + `refresh_token` opaco de 30 días almacenado como hash SHA-256 en `refresh_tokens` con revocación en `POST /auth/logout`.
- **Rate Limiting** por IP/usuario en `POST /auth/register`, `POST /auth/login` y `POST /posts`.
- **Modo Invitado (Auth Opcional)** en `/posts/feed`, `/users/{userId}/profile`, `/users/{userId}/stats` y `/users/{userId}/posts`.
- **Transacciones SQL atómicas** en:
  - `POST /posts`: inserta post e incrementa `users.poop_count` o `users.sex_count`.
  - `POST /posts/{postId}/like`: bloquea fila con `FOR UPDATE`, alterna `post_likes` y actualiza `posts.likes_count`.
  - `POST /users/{userId}/block`: bloquea usuario y elimina amistades/solicitudes previas.
- **Borrado lógico** (`DELETE /posts/{postId}`): marca `deleted_at = NOW()` sin restar del contador histórico.

## Tests
```bash
make test
```
