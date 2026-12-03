# Personal Wallet

Registro y planificación financiera personal, manual-first y de usuario único.
No ejecuta pagos ni accede a servicios financieros.

**Estado:** baseline de paquetes Go con SQLite y tests; **no hay aplicación
ejecutable, API ni frontend**. El stack aprobado incluye REST y React/TypeScript/
Vite, pero esas capacidades aún no están implementadas. No usar con datos reales.
Checkpoint, evidencia y pendientes: [STATUS](docs/STATUS.md).

## Setup y validación

Requisito: Go **1.26.8**, declarado en `server/go.mod`. El driver pure Go
`modernc.org/sqlite` está fijado en **v1.40.1**; no requiere SQLite CLI, CGO,
Node, Docker ni servicios externos para esta baseline.

Desde la raíz:

```sh
cd server
go mod download
go test ./...
go build ./...
go vet ./...
gofmt -l internal
```

Esperado: tests/build/vet exitosos y ninguna ruta en la salida de `gofmt`.
`go build ./...` compila bibliotecas: **no genera una aplicación utilizable**.
No existe todavía un comando de arranque. Los tests SQLite usan el driver real
con bases privadas en memoria o archivos de `t.TempDir()`, eliminados por Go.

## Mapa técnico y onboarding breve

| Ruta / símbolos | Responsabilidad y límites |
|---|---|
| `server/internal/money/money.go`: `Amount`, `Parse`, `Rate`, `PercentFloor` | `int64` en unidades menores + moneda explícita PEN/USD (2 decimales). Tasas derivadas con `big.Rat`; porcentajes con `big.Int`. Los límites y validaciones pendientes están en STATUS. |
| `server/internal/money/money_test.go` | Siete tests de aritmética ordinaria, parsing, formatting, tasas AC4 y redondeo. No prueban operaciones persistidas ni todos los extremos numéricos. |
| `server/internal/ledger/ledger.go`: `Service`, `InTx`, `AccountBalance`, `AccountUnassigned`, `FundBalance`, `FundAllocatedIn` | Helpers de errores, IDs, fechas, transacciones y lecturas `SUM`. Unassigned = saldo − allocations, no se almacena. No implementa creación de cuentas, movimientos ni allocations. |
| `server/internal/sqlite/db.go`: `Open`, `migrate`, `migrationFS` | Abre la conexión, configura PRAGMAs y `_txlock=immediate`, aplica SQL embebido y registra versiones. Pool de una conexión retenida. |
| `server/internal/sqlite/migrations/0001_init.sql` | Esquema previsto: cuentas, events/legs, funds/allocations, planificación y reconciliación. Tablas existentes no equivalen a funcionalidades implementadas. |
| `server/internal/sqlite/db_test.go` | Integración real: inicialización/repetición, close/reopen, aislamiento, FK/constraints representativas, rollback de migración y locking de `ledger.InTx`. |

**Dependencias:** producción `ledger → money`, `ledger → database/sql`,
`sqlite → database/sql + modernc.org/sqlite + SQL embebido`; `money → stdlib`.
Los tests SQLite también importan `ledger` para comprobar el helper real con el
driver. No hay todavía composition root ni dependencia de producción
`ledger → sqlite`.

**Recorrido real disponible:** test → `sqlite.Open` → `sql.Open` → configuración
por conexión → `migrate` → `schema_migrations` → SQL embebido dentro de una
transacción → commit. Las llamadas posteriores omiten versiones ya registradas.
Si el SQL falla, se revierte esa migración y no se registra como aplicada.
No hay todavía flujo API → dominio → persistencia.

El driver usa `BEGIN DEFERRED` por defecto. Nuestro DSN fija `immediate` según
ADR-0002: incluso una transacción cuyo cuerpo solo lea reserva el writer.
`SetMaxOpenConns(1)` limita el pool, pero por sí solo no implementa ese locking
entre handles. La memoria privada se pierde al cerrar/reemplazar su conexión;
no cambiar su configuración de pool para conservar datos.

## Validación manual asistida — pendiente del owner

Desde `server/`, ejecutar cada comando e inspeccionar el test indicado:

| Objetivo / comando | Resultado esperado y límite |
|---|---|
| `go test -count=1 -v ./internal/money` | Siete tests PASS, incluyendo AC4: 3.7000 y 3.6634. Solo tasas, no una conversión persistida. |
| `go test -count=1 -v ./internal/sqlite -run 'Test(OpenInitializesSchema\|MigrateRepeatedInitialization\|MigrationFailureRollsBack)$'` | Esquema creado; migración registrada una vez; fallo sintético revierte DDL. |
| `go test -count=1 -v ./internal/sqlite -run 'TestOpen(ReopensPersistentDatabase\|MemoryDatabasesAreIsolated)$'` | Un registro sintético sobrevive close/reopen; dos bases en memoria no comparten settings. No prueba reinicio de proceso, crash ni backup/restore. |
| `go test -count=1 -v ./internal/sqlite -run 'Test(ForeignKeysOnReplacementConnections\|ExistingConstraints)$'` | FK activas en conexiones nuevas; rechazos CHECK/UNIQUE/FK esperados. No prueba todos los invariantes financieros. |
| `go test -count=1 -v ./internal/sqlite -run 'Test(DriverDefaultTransactionIsDeferred\|LedgerTransaction.*)$'` | Control deferred permite dos BEGIN; configuración immediate rechaza el segundo con SQLITE_BUSY; commit/rollback liberan el lock. |
| `go test -race -count=1 ./...` | Sin fallos ni races detectadas en los caminos ejecutados; no prueba concurrencia financiera todavía inexistente. |

Registrar resultado observado y dudas en el próximo checkpoint; **los PASS del
agente no sustituyen la aceptación del owner**. Ante un fallo, guardar nombre
del test y salida, contrastar con su aserción y ejecutar solo ese test con
`-count=1 -v -run TestNombre`. No introducir datos reales para diagnosticarlo.

## Fuentes y evolución documental

- [AGENTS.md](AGENTS.md): instrucciones estables y autorización por incremento.
- [Playbook v0.1](AI_ENGINEERING_PLAYBOOK_V0.1.md): referencia metodológica;
  adaptación aprobada en AGENTS, no requisitos de producto.
- [Spec financiera](docs/specs/domain.md): fuente principal de comportamiento,
  invariantes y aceptación. [ADRs](docs/adr/): por qué se decidió la arquitectura.
- [Contexto histórico](docs/PRODUCT_CONTEXT.md): discovery previo, no contrato técnico.

Modalidad **B** por defecto para funcionalidad relevante; A para delegación
acotada y C para implementación del owner. Staging/commit requieren autorización
explícita. No continuar automáticamente con el MVP tras cerrar un incremento.

Crear documentación/skills solo cuando se cumplan estos triggers:

| Artefacto diferido | Trigger |
|---|---|
| `ARCHITECTURE.md` | Flujo completo real entre API, dominio y persistencia. |
| `CODEBASE_MAP.md` | README insuficiente para navegar el código. |
| Skill `project-navigation` | Navegación convertida en workflow recurrente. |
| Skill `ledger-invariant-review` | Operaciones financieras y tests de sus invariantes existentes. |
| `RUNBOOK.md` | Procedimientos operativos y de recuperación relevantes. |
| Agentes especializados | Responsabilidades recurrentes que justifiquen especialización. |

No crear `DOMAIN.md` mientras la spec financiera cubra esa responsabilidad.
