# Arquitectura implementada — cuentas físicas y virtuales

## MVP-04 · Cobros y reparto backend/API/SQLite

[Contrato](specs/income-distribution.md). Sin frontend nuevo, por cambio de
secuencia aprobado; no cambia stack/dos libros ni requiere ADR nuevo.

- `httpapi/income_distribution.go` conserva guards y JSON estricto. Cobros,
  reglas y confirmaciones usan `recordOnce` y el lock transaccional existente.
- `ledger/collections.go`: `CollectPlan` registra mediante `recordMovementTx`
  o vincula un ingreso completo; evento/revisión/vínculo/resultado son atómicos.
  La revisión durable identifica el vínculo inmutable que devuelve event_id.
  Si esa lectura de respuesta falla tras commit, retry conserva ambos IDs.
  `plans.go` expone collections aparte de payments y deriva ejecución/remanente.
- `income_rules.go`: versiones inmutables con extremos derivados, validación
  de prioridades y suma porcentual en cada frontera de vigencia; moneda fija
  por identidad y revisión observada. No interpreta reglas legacy.
- `income_distribution.go`: fijos ordenados y porcentajes de base común.
  `projectWalletWithContributions` alimenta la proyección mediante SELECT y
  `json_each`, sin insertar/eliminar filas temporales ni writes al previsualizar.
  Se usan enteros exactos, también al transportar las propuestas internas.
- El digest SHA-256 vincula propuesta/estado de billetera; no es autenticación.
  Confirmación recalcula bajo lock, persiste snapshot y operaciones positivas
  con vínculos a versiones. Un reparto por ingreso; retry devuelve su ID.
  virtual_operations.event_id conserva semántica exclusiva de gasto.
- `corrections.go` mantiene cobro/reversa/revisión y bloquea ingreso repartido
  o esperado cerrado; no libera propósitos automáticamente. Las lecturas de
  liquidez y archivo de cuentas usan los estados derivados actualizados.
- Migración 0011 añade seis tablas append-only sin alterar tablas legacy ni
  fingerprints/resultados previos. Inventory de recovery: estas seis tablas,
  snapshots, planning_writes, operaciones/wallet_order y resultados durables.
  Upgrade/reopen no equivale a export/restauración.

Verificación: servicios/HTTP/SQLite y smoke del ejecutable real con IP/localhost,
respuesta descartada/retry y reinicio; no browser E2E nuevo ni UI integrada.

## MVP-01 · Cierre backend/API/SQLite (sin UI nueva)

Contrato: [Tracker backend](specs/tracker-backend.md). `httpapi/tracker.go`
registra conversiones, correcciones, metadata/archivo, historial y reportes;
conserva el guard Host/Origin y JSON estricto. Mutaciones usan `recordOnce`
antes de validaciones mutables, con discriminante de operación y `BEGIN IMMEDIATE`.

- `conversions.go`: un evento/tres legs (fee cero omite su leg), validación de
  ambas aperturas/cierres y proyección de propósitos en ambas monedas.
- `corrections.go`: espeja legs físicas y entradas virtuales en la misma
  transacción. El ledger firmado `allocation_entries` representa la devolución
  al propósito, conservando `wallet_order` y cierres anteriores. Ajustes apuntan
  a la apertura mediante `opening_adjustments`, sin usar el vínculo único de reversa.
- `plan_payment_reversals` conserva pago/reversa/revisión; `readPlan` excluye el
  pago corregido solo del ejecutado actual, no de la historia. La revisión usa
  el storage action `edit` existente; la API lo identifica como `correction`
  por su vínculo explícito, sin reconstruir tablas legacy. Planes cerrados bloquean
  reversas. `PayPlan` rechaza gastos ya revertidos.
- `account_lifecycle.go`: edición/archivo y snapshot append-only de cada cambio,
  resultado durable mediante `planning_writes`. Archivo comprueba saldo exacto,
  última referencia de planes abiertos, esperados y conciliaciones legacy abiertos
  bajo el mismo lock (sin implementar conciliación).
  Las versiones empiezan con la primera edición/archivo; no inventan metadata previa.
- `reporting.go`: lecturas en una instantánea, un evento con todas sus legs;
  `Events` mantiene DTO local con importe neto y campos nuevos aditivos.
  `big.Int` agrega saldos, flujos y correcciones sin `SUM` SQLite ni floats.
  Los reportes usan saldo al corte y metadata actual, no clasificación histórica.
- 0010 agrega tablas/índices/triggers y la vista `financial_effects`; mensual y
  periodos reutilizan esta interpretación para BL-04. No se excluye el original
  por estar revertido. Sin cambios a hashes/resultados anteriores.

Lecturas Wallet/Liquidity permiten sobreasignación originada en ajustes y
devuelven `overallocated`/Sin asignar negativo, sin permitir fondos negativos.
Escrituras ordinarias conservan cierres estrictos: una discrepancia histórica
requiere resolución explícita en el primer cierre afectado, no solo dinero hoy.
La UI anterior no incorpora todavía el aviso específico ni controles nuevos.
No nuevo ADR ni dependencias; recuperación futura debe incluir las tres tablas
nuevas, `planning_writes`, entradas firmadas y resultados. Upgrade/reopen no es restore.

## MVP-01 · Transferencias físicas de igual moneda

`TransferPanel` → resumen/confirmación → `POST /api/transfers` → `Transfer` →
`recordOnce` / `BEGIN IMMEDIATE`: valida dos cuentas activas distintas, moneda,
importe y fecha de ambas aperturas; inserta evento `transfer`, atribución de
ciclo automática y legs `source`/`destination`. `checkDailyCloses` comprueba
ambas cuentas antes de guardar el resultado durable y hacer commit.
`account_id` del resultado idempotente referencia el origen, reutilizando el
contrato de resultados de eventos; payload con discriminante `operation` evita
colisiones con otras operaciones. No migración ni dependencia nuevas.

No se escriben operaciones virtuales: cada fecha tiene cambio patrimonial neto
cero por moneda, incluso si todo está asignado. Fondos y Sin asignar no cambian;
el reporte de liquidez sí refleja el traslado entre clases líquida/reservada.
`Events` conserva el mismo evento en los dos historiales con el signo local.
El incremento backend posterior agrega legs/roles y contraparte sin duplicar
una conversión por su fee.

La UI guarda key/body antes de enviar, congela un intento incierto y lo recupera
en la misma pestaña tras reload. Un rechazo restaura edición con campos intactos;
éxito con lectura fallida conserva confirmación y reintenta solo GET. El resumen
no escribe. Sin cambios al modelo de dos libros/ADRs ni ejecución bancaria.
El inventario de recuperación ya incluye eventos/legs y resultados; reapertura
y retry no equivalen a backup/restore.

## MVP-03.4 · Liquidez conservadora

`LiquidityPanel` → `GET /api/liquidity?currency=…` → `Liquidity` → `InTx`:
`projectWallet`, legs físicas, `readPlan` y versiones del buffer se leen bajo
una sola instantánea. Acumuladores `big.Int` evitan overflow entre cuentas,
fondos y compromisos; JSON strings/BigInt conservan exactitud. Sin escrituras
al consultar. Se reutilizan proyección/cierres y pendiente de planes existentes.
Orden estable por vencimiento y creación persistida consume cada fondo una vez.
No hay atribución bancaria del propósito ni simulación de saldos futuros.

`POST /api/liquidity/buffer` → `SetLiquidityBuffer` → `recordOnce`:
comprueba versión observada, añade `planning_writes` + versión inmutable +
resultado idempotente en la misma transacción. Migración 0009 añade
`liquidity_buffer_versions` con secuencia/índice y triggers append-only;
tabla legacy preservada sin inferir un buffer aprobado. La UI congela key/body
inciertos en sessionStorage, recupera importe al reload y separa éxito de GET
fallido. Lectura nueva externa invalida el snapshot mostrado; no muestra cifras
de la moneda anterior mientras carga. Parámetro buffer nunca modifica libros.

No nuevo ADR: stack/dos libros/atomicidad no cambian. Inventario futuro de
recuperación incluye versiones del buffer y resultados; upgrade/reopen no son
backup/restore. Regla compartida en dominio §6 y contrato 03.4 en la spec.

## MVP-03.3 · Planes versionados y pago único

`PlansPanel` → `/api/plans` → `CreatePlan` / `UpdatePlan` / `CancelPlan` /
`PayPlan` → `recordOnce` / transacción inmediata. Migración 0008 añade `plans`,
`plan_versions` y `plan_payments`, con identidad/moneda inmutables, revisiones
ordenadas por secuencia y vínculos append-only. Se reutiliza `planning_writes`
para guardar el resultado idempotente; no se cambia el fingerprint de clientes
previos. Tablas legacy de planes se conservan sin reinterpretación.

`PayPlan` verifica versión observada, estado abierto, referencias activas,
compatibilidad y pendiente. Al registrar invoca `recordMovementTx`, el mismo
cuerpo transaccional que usa `RecordMovement`: fecha/cierre físico, propósito
virtual y atribución de ciclo se conservan. No hay transacción anidada. Evento,
vínculo, revisión y resultado se confirman juntos. Al vincular un evento existente
solo se escribe vínculo/revisión; no se vuelve a ejecutar el gasto.

La PK por `event_id` impide aplicar un gasto a dos compromisos, incluso con
keys distintas. Una revisión cambia con cada pago/edición/cancelación y bloquea
escrituras sobre un snapshot obsoleto. `Plans` lee revisiones y vínculos en una
instantánea; ejecutado/pendiente/cancelado son derivados exactos, acotados al
total int64 de cada plan. No se agregan monedas ni se calcula liquidez.
El esperado usa la misma identidad versionada que recibirá cobros en 04.1;
no hay un segundo ledger de ingresos ni endpoint de cobro en 03.3.

La UI guarda path/body/key del intento incierto en la pestaña y congela nuevas
mutaciones de planes. Confirmado + consulta fallida conserva éxito y reintenta
solo GET. El borrador retiene la revisión observada, no se actualiza silenciosamente
ante un refresh externo. Referencias históricas y eventos vinculados son visibles.
Sin dependencias, scheduler ni cambios a los dos libros/ADRs.

## MVP-03.2 · Ciclos manuales y periodos

`PlanningPanel` → `/api/cycles` → `StartCycle` → `recordOnce` / `BEGIN IMMEDIATE`:
comprueba `previous_id`, proyecta ambas monedas, abre ciclo y guarda cierres de
fondos de gasto como `virtual_operations` enlazadas mediante `cycle_rollovers`.
No genera income ni cambia el patrimonio físico/Sin asignar. La primera apertura
conserva saldos legacy y establece el corte de política; futuras aperturas
trasladan el remanente a Sobrante. No hay cierre separado ni scheduler.

0007 añade `budget_cycles`, `cycle_events`, `planning_calendars`,
`period_budget_versions`, resultados `planning_writes` y `wallet_order`.
El orden se migra por timestamp/ID previo y se añade por triggers, fijando
secuencia persistida para hechos virtuales de la misma fecha. La proyección
legacy conserva su orden/rollovers hasta el primer ciclo; después aplica solo
los cierres explícitos. Backdating no puede reescribir un cierre ejecutado.
El cierre diario físico sigue siendo el checkpoint de solvencia.

`RecordMovement` guarda la atribución en la misma transacción. El campo nuevo
omitempty conserva replay previo; ni el mes de registro ni una apertura posterior
reasignan eventos. `PeriodBudgets` agrega legs por ciclo y fecha efectiva con
`big.Int`. Los controles ciclo/semanal/weekend comparten eventos, no suman sus
consumos; `cycle_total_minor` se calcula una sola vez. Calendarios versionados
y rangos guardados evitan reinterpretar controles al cambiar configuración.
03.1 conserva su API/reporte por mes calendario. Contrato en
[MVP-03](specs/budget-liquidity.md); justificación en ADR-0002.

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
