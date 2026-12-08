# Arquitectura implementada — cuentas físicas y virtuales

## MVP-03.1 · Categorías y límites mensuales

`BudgetPanel` → `/api/categories`, `/api/budgets` → `CreateCategory`,
`UpdateCategory`, `SetBudget` → `recordOnce` / transacción inmediata.
0006 conserva categorías/eventos y tablas legacy; no infiere meses de los
presupuestos antiguos sin contrato temporal. `monthly_budget_versions` registra
versiones append-only; `revision` ordena cambios aunque compartan timestamp.
Se reconstruye la tabla de resultados idempotentes conservando todos los
hashes/IDs anteriores y añadiendo resultados de categoría/versión.

`MovementInput.CategoryID` se omite del JSON cuando está vacío para preservar
fingerprints previos. Se valida categoría activa de gasto antes de insertar
el evento. Las referencias ejecutadas no se editan; `Events` muestra nombre
actual mediante join. El tipo es inmutable y el archivo no elimina historia.

`MonthlyBudgets` lee una instantánea de categorías, versiones y legs de gastos
por moneda/mes efectivo. Agrega con `big.Int`, devuelve strings exactos incluso
si el consumo entre cuentas supera int64. Límite/restante nulos representan
«Sin presupuesto». No afecta los dos libros ni aprueba liquidez planificada.
Correcciones, subperiodos y restore quedan fuera de este incremento.

MVP-02: `VirtualWallet` → `/api/funds`, `/api/allocations` → `CreateFund` /
`Allocate` → `recordOnce` → SQLite. `GET /api/wallet/{currency}` lee una
instantánea consistente. `projectWallet` recorre las dos historias por fecha,
con enteros exactos, y aplica el cierre mensual antes de hechos del mes nuevo.
`RecordMovement` comprueba el cierre físico y la cobertura virtual antes del
commit. La lectura es proporcional a la historia; no hay proyecciones cacheadas.

Estado 2026-12-03: existe un flujo real UI/API/dominio/persistencia. No describe
como implementado todo el [MVP](specs/mvp.md). Decisiones: [ADR-0001](adr/0001-stack-and-architecture.md)
y [ADR-0002](adr/0002-ledger-model.md).

```text
React (formulario + intento pendiente)
  → fetch /api/accounts (minor units string, key estable)
  → httpapi (estructura, límites, Host/Origin, errores)
  → ledger.CreateAccount (validación, fecha efectiva, deduplicación)
  → database/sql transaction BEGIN IMMEDIATE
      accounts + events(opening) + legs + idempotent_requests
  → commit o rollback completo
  → IDs → GET account/events → saldo derivado e historial
```

## Límites

- `cmd/wallet` compone SQLite, ledger, API y estáticos. Solo escucha loopback.
- `ledger` depende de money y database/sql, no importa sqlite/httpapi.
- `sqlite` configura el driver y aplica SQL embebido; no decide políticas UI.
- `httpapi` traduce contratos/errores, sin mantener balances.
- `web` no es autoridad financiera. Usa strings/BigInt y muestra errores de backend.
- No ORM, repository genérico, event sourcing, colas ni servicios externos.

Corrección UX 2026-12-07: `main.tsx` compone pantalla/consultas; `forms.tsx`
separa setup y creación con feedback/foco propios y conserva el pending key/body.
`api.ts` conserva status/code/field del error ya existente. No se modifica el
contrato del servidor: tras un POST confirmado, un fallo de GET se presenta como
lectura pendiente y solo se reintenta esa consulta. Placeholders no son valores
monetarios ni defaults enviados al backend.

## Exactitud, tiempo e historia

Importes almacenados int64; wire string para evitar pérdida en JavaScript.
Cada cuenta tiene una moneda inmutable; saldo = SUM(legs), no cache almacenado.
Las aperturas, incluidas cero, no son ordinary income. No se suman currencies.

`effective_date` es date-only; `created_at` es timestamp UTC de registro.
Timezone inicial explícita; cambio con cuentas existentes no soportado en este
recorrido. El helper legacy `NormalizeDate` no define la semántica nueva.

0002 añade fecha efectiva, timezone, deduplicación y triggers. Migra fechas
legacy copiando su prefijo de calendario, sin alterar timestamps/importes.
Esto no es un import de registros reales ni reconstrucción de su timezone.
Los triggers bloquean UPDATE/DELETE de events/legs y currency mismatch;
el servicio completa el contrato atómico. No implica que arbitrarios writes
SQL externos implementen todas las invariantes del futuro producto.

## Seguridad y límites actuales

JSON acotado/estricto, parámetros SQL, Host/Origin allowlists, sin CORS abierto,
CSP same-origin, no access logs con datos. No autenticación remota: solo entorno
personal local de confianza. Borradores pendientes son datos sintéticos en
sessionStorage; no hay backup/restauración ni protección frente a procesos locales.

Corrección 2026-12-06: `cmd/wallet.localOrigins` incluye el listener loopback real
y `localhost` en su puerto efectivo. Vite se habilita solo con `-dev` y puerto
exacto (`-dev-port`, default 5173), para aliases localhost/127.0.0.1. El proxy
cambia Host al target pero conserva Origin; el backend no confía en
X-Forwarded-Host. Orígenes externos/null, otros puertos/esquemas y metadata
cross-site siguen rechazados. El 403 informa el campo rechazado sin volcar
headers ni datos financieros.

## Ingresos y gastos

`MovementForm` → `POST /api/accounts/{id}/events` → `RecordMovement` →
`recordOnce` / `InTx`. Apertura y movimientos comparten la deduplicación persistida;
0003 renombra la referencia a evento sin cambiar claves, hashes o resultados.
El payload del movimiento incluye cuenta y tipo. El backend determina el signo,
escribe un evento y una leg, y valida dentro de la misma transacción. Un error
antes del commit revierte evento, leg y resultado de replay.

`checkDailyCloses` recorre las legs de una cuenta por fecha efectiva, acumula
exactamente (`big.Int` temporal) y valida al terminar cada día. Evita inventar
un orden financiero intradía e identifica el primer cierre negativo o fuera de
int64. Después `projectWallet` comprueba la fuente de fondos por moneda.
El coste crece con la historia de la moneda; no se guardan saldos.

El intento incierto queda en la pestaña por cuenta; seleccionar esa cuenta
después de reload lo recupera. Confirmación y actualización del detalle son
estados distintos. Las pruebas y el recorrido están en [README](../README.md);
aceptación humana y evidencia por incremento en [STATUS](STATUS.md).
