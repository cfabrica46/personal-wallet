# Backend · Go, REST y SQLite

Desde este directorio, `go run ./cmd/wallet -db synthetic.db` abre o crea la base y sirve la UI compilada. Para el modo API sin estáticos o el proxy Vite usar `-dev`. [Arranque, URLs y límites locales](../README.md#arranque-local).

## Dónde seguir una operación

| Límite | Responsabilidad |
|---|---|
| [cmd/wallet](cmd/wallet/) | Compone conexión, servicio, handlers y estáticos. `origins.go` calcula los orígenes permitidos según listener y modo. |
| [internal/httpapi](internal/httpapi/) | Rutas `net/http`, DTOs, JSON estricto/acotado, validación de Host/Origin y traducción de errores `{error:{code,message,field?}}`. El handler delega la decisión financiera al servicio. |
| [internal/money](internal/money/) | Importes int64 en unidades menores con moneda; parsing, operaciones y presentación de tasas/porcentajes. La API transporta dinero como cadenas decimales exactas. |
| [internal/ledger](internal/ledger/) | `Service` usa `database/sql` y dinero, sin depender del driver ni de HTTP. Aquí viven tanto eventos físicos y propósitos como presupuestos, planes, liquidez y distribución. |
| [internal/sqlite](internal/sqlite/) | Configuración del driver pure Go y [migraciones SQL embebidas](internal/sqlite/migrations/). No contiene políticas de presentación. |

**Escritura:** seguir el handler hasta el método de `Service`. En [replay.go](internal/ledger/replay.go), `recordOnce` compara la clave y el hash del payload normalizado **antes** de revalidar condiciones mutables. Una misma transacción escribe hechos, vínculos y resultado durable; en replay devuelve los IDs originales. Preservar los fingerprints de clientes anteriores al añadir campos opcionales.

**Saldos e historia:** `movements.go` comprueba cierres físicos diarios por fecha efectiva, separada del timestamp UTC de registro. El cálculo exacto no inventa un orden intradía. `wallet.go` proyecta ambos libros por moneda: conserva procedencia legacy, orden virtual persistido y cierres de ciclo inmutables. Un rechazo retroactivo puede señalar un cierre posterior al día introducido.

**Consultas y planificación:** `reporting.go` agrupa legs por evento; la vista `financial_effects` aplica efectos ordinarios y correctivos a sus respectivos periodos. Las sumas intermedias usan `big.Int`; no sumar importes con floats ni asumir que un agregado cabe en int64. `plans.go` deriva el pendiente de revisiones y vínculos; crear o vincular un pago/cobro reutiliza el movimiento físico, sin duplicarlo. `income_distribution.go` proyecta el preview sin escrituras y recalcula bajo lock antes de guardar el snapshot. El token del preview y la clave de reintento cumplen funciones distintas.

No extender las garantías de un flujo a todo el paquete `money`: `Amount.Neg` no comprueba el mínimo int64 y `Rate` está pensado para magnitudes de conversión positivas.

## Persistencia

[db.go](internal/sqlite/db.go) configura foreign keys por conexión, WAL para archivos, busy timeout y `_txlock=immediate`; `BEGIN IMMEDIATE` serializa escritores incluso entre handles. Esta política también afecta lecturas que abren transacción. El pool mantiene una conexión; en `:memory:` su vida determina la de la base privada.

Las migraciones se ordenan por nombre y se registran en `schema_migrations` dentro de la misma transacción que su SQL. Añadir una migración para evolucionar bases existentes. Los triggers de moneda e historia complementan al servicio; SQL externo no sustituye sus validaciones. Preservar en upgrades IDs, fechas, referencias y replay sin reinterpretar tablas legacy.

## Verificación desde `server/`

```sh
go test ./...
go test -race -count=1 ./...
go build ./...
go vet ./...
go mod verify
gofmt -l cmd internal
```

Las pruebas junto a los paquetes cubren fronteras de dinero, rollback, concurrencia, evolución del esquema y seguridad negativa. Para probar distribución contra un proceso real con reinicio: `go test ./cmd/wallet -run TestIncomeBackendExecutableRestart -count=1 -v`. Para aceptación consultar los [recorridos por capacidad](../docs/STATUS.md).
