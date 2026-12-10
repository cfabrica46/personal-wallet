# Current status

## Checkpoint actual — MVP-04 backend/API/SQLite, 2026-12-08

- Owner solicitó implementar todos los puntos de MVP-04 después del plan
  recomendado: 04.1 cobros, 04.2 reglas/preview, 04.3 confirmación.
  Frontend deliberadamente pospuesto hasta terminar los backends de los MVP.
  No autorización para MVP-05, restore, datos reales ni staging/commit/push.
  [Contrato](specs/income-distribution.md). Aceptación owner **pendiente**.
- Modalidad B; **C3/U2/R3**, varios módulos, reglas/vigencias e historia/dinero.
  Aprendizaje: separar expectativa, ingreso ejecutado y asignación virtual.
  Skill domain-discovery reutilizada para invariantes y contrato; sin skills de
  UI por exclusión expresa del frontend. No agentes/dependencias nuevas.
- Git de entrada sucio en main, con transferencias y cierre backend MVP-01
  previos sin commit, incluidos cambios web. Preservados; ningún archivo web
  modificado por este incremento. Aceptaciones anteriores pendientes no inferidas.

### Implementado

- `CollectPlan`: ingreso nuevo + revisión/vínculo atómicos, o vínculo de ingreso
  existente completo sin duplicarlo; parciales, rechazo de sobrecobro y revisión
  observada. Fecha prevista permanece; cuenta explícita debe coincidir.
  `Plans` añade collections aparte de payments; liquidez/archivo consumen los
  nuevos estados. Extraordinarios siguen ingreso ordinario, sin esperado ficticio.
- `IncomeRules`/Create/Update: versiones inmutables, moneda fija, intervalos
  derivados [desde,siguiente desde), starts crecientes por identidad,
  desactivación explícita y control de revisión. Valida prioridades activas
  únicas y suma porcentual <=10000 bp en todas las fronteras temporales.
- `PreviewDistribution`: fijos primero, parcialmente financiados por ingreso;
  porcentajes sobre base común posterior a fijos, floor exacto y residuo libre.
  Proyección SELECT-only con propuestas, sin inserts temporales ni aportes.
  Comprueba cierres históricos, no solo saldo actual; devuelve bloqueo explícito.
- `ConfirmDistribution`: recalcula bajo lock y compara digest de snapshot;
  stale exige otra revisión. Un reparto por ingreso, snapshot/versiones/operaciones
  positivas/resultado durable atómicos. Retry devuelve ID original. Ceros quedan
  en snapshot, no crean operaciones. Patrimonio físico intacto.
- `Reverse`: cobro parcial de esperado abierto restaura pendiente y avanza
  revisión atómicamente. Esperado cerrado o ingreso repartido bloquea reversa;
  preserva historia y no libera propósitos automáticamente.
- Migración **0011** añade seis tablas append-only sin reinterpretar legacy
  ni cambiar fingerprints/resultados previos. Resultados de cobro usan revisión
  durable y su vínculo inmutable para resolver event_id también en replay.
  No se debilitaron los CHECK de resultados ni virtual_operations.event_id.
- Rutas/DTOs/errores en la spec y `httpapi/income_distribution.go`; guards y JSON
  estricto conservados. `money.PercentFloor` ahora retorna error para operandos
  fuera del contrato (moneda/negativos/bp), sin overflow intermedio.

### Evidencia y límites

- TDD inicial rojo por servicios/DTOs ausentes. Caso base después PASS.
  Se corrigió SQL ambiguo `created_at` al ampliar los joins y la primera forma
  de resultado que mezclaba planning_id con account/event (CHECK lo rechazó):
  se usa revisión + vínculo durable, no un bypass del esquema.
  Fixture de timezone había usado un helper que configura UTC; reemplazada por
  apertura explícita en Lima, sin relajar la frontera de fecha financiera.
- Desde `server/`: `go test -race -count=1 ./...` PASS;
  `go build ./...`, `go vet ./...`, `go mod verify` PASS;
  `gofmt -l cmd internal` sin archivos. Concurrencia/replay repetidos:
  `go test ./internal/ledger -run 'TestIncomeConcurrent|TestIncomeDistributionConcurrent' -count=10`
  PASS.
- Nuevos tests ledger cubren ID-01–07: parciales/vínculo/cierre/cancelación,
  corrección abierta y bloqueo cerrado/repartido, base común, fijos insuficientes,
  floor/ceros/MaxInt64/PEN/USD, AC10 30%→40%, vigencias/deactivación/empates/exceso,
  stale por regla/disponibilidad, déficit histórico pese a ingreso posterior,
  cierre mensual de ciclo, preview sin `total_changes()`, archivo/reversa,
  append-only, fallos inducidos y competencia entre handles/keys.
- HTTP prueba todas las rutas nuevas, JSON/campos/key/Host/Origin hostiles sin
  operaciones nuevas. SQLite prueba upgrade desde 0010 preservando plan,
  hash/replay/importe y foreign_key_check/integrity. Conteos esperados avanzan
  de diez a once, conservando fixtures históricas.
- `go test ./cmd/wallet -run TestIncomeBackendExecutableRestart -count=1 -v`
  PASS: construye binario, ejecuta API por IP/localhost, descarta respuesta ya
  confirmada, reintenta y reinicia base sintética; snapshot/IDs persistentes.
  También incluido en la suite race (binario hijo normal, no instrumentado).
- **Checklist README ejecutado literalmente** mediante extracción del bloque
  Python; solo URL reemplazada por puerto temporal aislado. PASS contra binario
  real con SQLite sintética, IP/localhost y reinicio: físico 10000, fondo 4000,
  Sin asignar 6000; dos cobros, un reparto, histórico intacto, stale y reversa
  repartida rechazados. Sin bases/procesos del owner ni datos reales.
- Sin frontend nuevo ni browser E2E ejecutado en este incremento; no se presenta
  smoke HTTP/build como navegador o aceptación humana. Suite web previa no
  reejecutada. No auth remota, paginación/gran volumen, backup/restore, corte real
  de red, reversas de planes cerrados/ingresos repartidos, anulación del reparto,
  split de ingreso entre esperados ni reparto repetible.
- Limitación explícita de reglas: no insertar vigencias antes de otra versión
  ya registrada; digest conservador puede caducar por metadata/estado aunque
  importes coincidan. Solo evaluación sintética hasta recovery verificado.

### Aprendizaje, documentación y continuidad

- Recorrido: POST collections → `CollectPlan` → `recordOnce`/`recordMovementTx`
  → ingreso/revisión/vínculo/resultado → GET plans/liquidity. Luego preview →
  versiones vigentes → base común → `projectWalletWithContributions` →
  digest → confirm → snapshot/operaciones/vínculos/resultado → GET distributions.
  Diagnosticar con fecha efectiva, versión, bases, primer cierre y código de
  bloqueo; no confundir remanente del ingreso con Sin asignar global.
  Respuesta incierta: misma key/body; confirmado + GET fallido: solo lectura.
- DIA: actualizados README/checklist/mapa, spec de feature y dominio §5,
  arquitectura, estrategia MVP y roadmap para registrar backend-first aprobado,
  implementación real y frontend/aceptación pendientes. Sin ADR nuevo:
  stack/dos libros/atomicidad no cambiaron. Recovery futuro debe incorporar seis
  tablas nuevas, snapshots, planning_writes, operaciones/wallet_order/resultados;
  no se implementó ni verificó export/restore.
- [Checklist owner](../README.md#validación-backend-mvp-04--aceptación-pendiente)
  preparado y comprobado por agente, pendiente de observados/aceptación humana.
- Git de cierre inspeccionado; `git diff --check` PASS. Sin staging/commit/push;
  baseline previo conservado. Propuesta no ejecutada:
  `feat: add versioned income collections and atomic distributions`.
  Archivos nuevos propios:
  `server/cmd/wallet/income_smoke_test.go`,
  `server/internal/httpapi/income_distribution{,_test}.go`,
  `server/internal/ledger/{collections,income_rules,income_distribution,income_distribution_test}.go`,
  `server/internal/sqlite/income_distribution_test.go`,
  `server/internal/sqlite/migrations/0011_income_distribution.sql`.
  Deltas propios compartidos con baseline: README,
  `docs/{STATUS,ARCHITECTURE,IMPLEMENTATION_ROADMAP}.md`,
  `docs/specs/{domain,mvp,income-distribution}.md`,
  `server/internal/httpapi/api.go`, `server/internal/ledger/{plans,wallet,corrections}.go`,
  `server/internal/money/{money,money_test}.go`,
  `server/internal/sqlite/{db_test,tracker_test}.go`.
  Separar hunks del trabajo previo antes de autorizar staging; excluir web,
  otros deltas MVP-01, bases/binarios/logs/builds/sesiones/test-results.
- Próxima salida: owner revisa/acepta API o reporta discrepancias. Frontend queda
  pospuesto; MVP-05 requiere su propio contrato/alcance autorizado, sin avance
  automático ni declarar completa la entrega integrada.

## Checkpoint anterior — MVP-01 backend/API/SQLite, 2026-12-08

- Owner pidió toda la deuda MVP-01 únicamente en backend/base de datos y aprobó
  el contrato propuesto, incluido BL-04 backend y el bloqueo recomendado de
  reversas sobre pagos de planes completados/cancelados.
  [Contrato/plan](specs/tracker-backend.md). Sin autorización para UI nueva,
  staging/commit/push, MVP-04/05, export/restore o datos reales.
- Modalidad B, C3/U2/R3: varios módulos, correcciones e historia financiera.
  Aprendizaje: separar actividad ordinaria, efecto correctivo y saldo al corte.
  Skill domain-discovery reutilizada para invariantes/decisiones/aceptación;
  sin diseño/revisión de UI nueva ni necesidad de cargar skills visuales.
- Git de entrada en `main` con incremento de transferencias sin commit
  (README/docs/API/accounts y web modificados; servicio/tests/panel transfer
  untracked). Preservado; ningún cambio frontend adicional en este incremento.

### Implementado

- `Convert` + `/api/conversions`: importes ejecutados PEN↔USD, fee origen separado,
  tasas derivadas exactas half-even, dos aperturas/cierres/cobertura virtual,
  evento atómico/idempotente. Fee cero omite leg; no ingreso por el abono.
- `Reverse` y `AdjustOpening` + rutas de eventos: motivo/fecha explícitos,
  legs/fees/propósitos espejados, vínculos en ambos sentidos y apertura intacta.
  Ajuste puede exponer sobreasignación; nunca sobregiro físico ni fondo negativo.
  Wallet/Liquidity añaden `overallocated`/Sin asignar negativo en lecturas.
  Escrituras ordinarias siguen exigiendo todos los cierres: déficit histórico
  requiere resolución explícita fechada, no solo ingreso posterior.
- Reversa de pago parcial: mantiene pago original, restaura pendiente/ejecutado
  y avanza revisión en la misma transacción. Bloquea planes cerrados y nueva
  vinculación de cualquier gasto revertido. API identifica revisión `correction`;
  storage conserva action `edit` con vínculo explícito sin reconstruir tablas.
- `UpdateAccount`/`ArchiveAccount`: moneda inmutable, metadata validada y
  snapshots de cambios; archivo solo cero/sin referencias pendientes (incluye
  esperados/conciliaciones abiertas legacy), bajo el mismo lock que movimientos/planes.
- Categorías de ingreso opcionales compatibles, con renombrado/archivo existente.
- `GlobalEvents`/`EventDetail`/`Reports`: filtros combinables inclusivos,
  evento único con todas las legs, metadata actual, saldos físicos al corte,
  flujos/correcciones/fees/ajustes y desglose por categoría/moneda. Reportes
  siempre PEN/USD con ceros; sin sumar monedas ni inferir tasas de mercado.
- `Events` local conserva campos anteriores y añade detalle; agrupa principal/fee
  sin duplicar evento. Saldos/historial/reportes agregan con `big.Int`, no SUM
  SQLite susceptible de overflow intermedio.
- BL-04 backend: `financial_effects` alimenta presupuestos por mes/ciclo/semana/
  weekend. Original permanece; reversa usa fecha/ciclo compatible propios.
- Migración 0010: `opening_adjustments`, `account_metadata_versions`,
  `plan_payment_reversals`, índices/vista/triggers. No dependencias nuevas.
  Upgrade desde 0009 conserva importes, hashes/IDs y replay previo.

### Validación y límites

- TDD inicial rojo por servicios/DTOs ausentes; luego caso FT-04 pasa.
  Suite inicial detectó expectativas de nueve migraciones: actualizadas a diez,
  sin cambiar fixtures previas ni debilitar invariantes.
- `server/`: `go test -race -count=1 ./...` PASS; `go build ./...`,
  `go vet ./...`, `go mod verify` PASS; `gofmt -l cmd internal` sin archivos.
  Nuevos tests en `ledger/tracker_backend_test.go`, `httpapi/tracker_test.go`,
  `sqlite/tracker_test.go`. Cubren moneda/precision/límites, fee cero/exacto/
  insuficiente, tasas half-even >safe integer, Lima/UTC, aperturas y cierres
  posteriores, AC14/15, BL-04, planes parciales/cerrados, referencias/archivo,
  reportes >int64, rollback en legs/propósitos/revisión/resultado durable,
  carreras entre handles, reopen/retry y upgrade/foreign keys/integrity.
- Repetición dirigida de concurrencia/replay:
  `go test ./internal/ledger -run 'TestBackendConcurrent|TestBackendDurableReplay' -count=10`
  PASS, además de la suite race.
- HTTP prueba rutas sobre SQLite real sintética, JSON/keys/filtros inválidos,
  Host/Origin hostil sin escrituras y compatibilidad de respuestas aditivas.
- `web/`: `npm test` 2/2, `npm run build`, `npm run test:e2e`
  **28/28 Chromium PASS**. Regresión heredada compilado/Vite × IP/localhost,
  incertidumbre/reload/retry/reinicio y precisión. Sin modificar tests/UI web
  del owner para este incremento. No es E2E de funcionalidades financieras nuevas.
- Smoke HTTP **con ejecutable real**: extraídos/ejecutados todos los bloques
  curl/Python del checklist README, base/puerto temporales aislados y `-dev`;
  saldos finales USD 101000/PEN 0 archivada, BL-04 +3000/−3000, historia completa
  idéntica tras reinicio real. PASS. Sin procesos/bases del owner ni datos reales.
  Se detectó al preparar el smoke que arranque sin compilado exige `-dev`:
  checklist corregido antes del handoff.
- Error de fixture: segunda conversión intentaba gastar el 2 de enero dinero
  devuelto el 3; se corrigió su fecha, no la validación de cierres.
- Límites: no UI nueva/dashboard visual ni aviso específico nuevo de
  sobreasignación en frontend; no paginación/prueba de gran volumen, auth remota,
  WCAG nueva, Safari/Firefox, backup/restore. Snapshots de metadata empiezan en
  la primera edición/archivo, no inventan nombres históricos previos.
  No reversas parciales, refunds, recategorización ni corrección de planes cerrados.
- Aceptación owner: **pendiente**, no inferida de aprobación del contrato,
  tests ni smoke. [Checklist API reproducible](../README.md#validación-backend-mvp-01-por-api--aceptación-pendiente).

### Aprendizaje, documentación y continuidad

- Recorrido: `httpapi/tracker.go` → `Reverse` (`ledger/corrections.go`) →
  `recordOnce`/`InTx` → evento/legs + `allocation_entries` + revisión/vínculo
  de pago → cierres/proyección → resultado durable/commit → `GlobalEvents`/
  `Reports`; `financial_effects` aplica el mismo signo a los presupuestos.
  Para diagnosticar, identificar primer cierre, fecha efectiva vs registro,
  moneda, tipo/rol de leg, original/reversa y revisión del plan. Retry incierto
  siempre key/body idénticos; no crear una key nueva para una lectura fallida.
- DIA: README incorpora capacidades/backend vs UI, comandos/checklist y mapa;
  dominio fija decisiones aprobadas; Tracker/MVP/BL-04 distinguen implementación
  backend de frontend/aceptación; arquitectura describe proyección/snapshots/
  reportes; nueva spec backend documenta contrato/API/pruebas/límites.
  No ADR nuevo: stack, dos libros y atomicidad ya estaban aprobados.
- Inventario futuro de recovery debe incluir las tres tablas nuevas, entradas
  de propósito espejadas, revisiones/resultados; upgrade/reopen no demuestra restore.
- Git: sin staging/commit/push. Propuesta **no ejecutada**, después de revisar/
  separar el baseline previo de transferencias:
  `feat: complete MVP-01 backend ledger operations and reports`.
  Archivos de este delta:
  `README.md`, `docs/{STATUS,ARCHITECTURE}.md`,
  `docs/specs/{domain,mvp,financial-tracker,budget-liquidity,tracker-backend}.md`,
  `server/internal/httpapi/{api,tracker,tracker_test}.go`,
  `server/internal/ledger/{accounts,account_lifecycle,conversions,corrections,reporting,tracker_backend_test,budgets,movements,periods,plans,wallet,liquidity}.go`,
  `server/internal/sqlite/{db_test,tracker_test}.go`,
  `server/internal/sqlite/migrations/0010_tracker_backend.sql`.
  Excluir web/cambios previos de transferencias de este delta, bases/builds/
  sesiones/traces/test-results. API/docs/accounts comparten diff con el baseline:
  no staging por archivo sin separar/revisar ambos incrementos.
- Siguiente salida: owner contrasta checklist API y acepta/reporta discrepancias;
  luego acordar integración frontend de MVP-01 y BL-04. Sin avanzar automáticamente.

## Checkpoint anterior — deuda MVP-01 · transferencias implementadas, 2026-12-08

- Owner aprobó transferencias físicas de igual moneda como incremento único y
  pidió inventario de deuda restante al cierre. No autorización para avanzar
  a conversiones/correcciones ni staging/commit/push.
- Modalidad B, C3/U2/R3: UI/API y dinero; aprendizaje: traslado físico vs
  reasignación virtual. Git de entrada limpio en `main`.
- [Contrato aprobado](specs/financial-tracker.md#transferencias--contrato-aprobado-2026-12-08):
  misma moneda/cuentas activas distintas, validación de ambas aperturas/cierres,
  débito/crédito atómicos, propósito intacto e idempotencia durable.
- Implementados servicio `Transfer`, ruta `/api/transfers`, contraparte en
  historial y `TransferPanel` con resumen, confirmación, errores y retry.
  Se reutiliza esquema 0009; no migración/dependencias nuevas.
- Validación Go: `go test -race -count=1 ./...` PASS final; `go build ./...`,
  `go vet ./...`, `go mod verify` PASS, `gofmt -l cmd internal` vacío.
  Primer TDD rojo por servicio/campos ausentes.
  El primer pase detectó que el resultado durable exige account_id+event_id:
  se referencia el origen sin debilitar constraints. `transfers_test.go` cubre
  PEN/USD, patrimonio completamente asignado, MaxInt64, ambas aperturas,
  frontera Lima/UTC, cierres posteriores insuficientes/overflow, archivo,
  conflictos de key, rollback entre legs/al guardar resultado, concurrencia
  entre handles, reopen/retry antes de validaciones mutables y atribución de
  ciclo inmutable sin consumo mensual/de ciclo. HTTP añade Host/Origin hostil,
  JSON/key/importe inválidos sin transferencias, replay y contraparte.
- Web: `npm test` (2), `npm run build` PASS. E2E dirigido de transferencias/
  origins **7/7 PASS**; suite completa final `npm run test:e2e`
  **28/28 Chromium PASS**, incluidos cuatro nuevos tests de transferencias.
  Compilado/Vite × IP/localhost con confirmación, cambio de liquidez,
  patrimonio/propósito intactos y reinicio real del backend/replay.
  Respuesta perdida/reload/retry con key/body idénticos; envío no recibido luego
  rechazado por saldo cambiado conserva campos; POST confirmado + GET fallido
  solo consulta. USD completamente asignado >Number.MAX_SAFE_INTEGER y
  confirmación por teclado; móvil 375px, landscape/texto ampliado y reduced motion.
- Errores E2E: primer pase llegó a registrar transferencia y falló por
  selector que omitía espacios del nombre accesible. Selector corregido;
  no se modificaron expectativas financieras para pasar.
- Skills: domain-discovery reutilizado para contrato/invariantes; frontend-design
  conserva paleta #192e38/#f3f6f5/#fff/#20594a/#973d33 y tipografía existente,
  composición izquierda origen/destino → datos → resumen/confirmación, sin
  rediseño/dependencias. ui-ux-pro-max búsqueda local de preservación de campos,
  confirmación y feedback; web-design-guidelines releído y aplicado a panel,
  integración e historial. Revisión añadió name/autocomplete y estado vacío.
  Capturas móvil/desktop inspeccionadas: sin overflow de página.
- Límites: solo Chromium; sin lector de pantalla/WCAG completa/Safari/Firefox,
  pruebas de gran volumen ni backup/restore. Fecha financiera ISO date-only y
  dinero exacto usan contratos existentes; no datos financieros en URLs.
  sessionStorage no protege tras cerrar pestaña/borrar storage; no datos reales.
- Checkpoint de aprendizaje: `web/src/TransferPanel.tsx` → resumen → POST →
  `httpapi/api.go` → `Transfer` (`ledger/transfers.go`) → `recordOnce` →
  evento/atribución/dos legs → `checkDailyCloses` de ambas → resultado/commit →
  GET de cuentas/wallet/historial. Para diagnosticar, revisar moneda, ambas
  aperturas y cuenta/primer cierre indicado, no solo saldo actual. Un traslado
  no requiere Sin asignar y no altera fondos; liquid→reserved sí cambia capacidad.
  Ante respuesta incierta, misma key/body; confirmado + GET fallido nunca POST.
- DIA: README añade capacidad/checklist/comandos, arquitectura describe flujo,
  Tracker fija contrato/evidencia y MVP conserva deuda explícita. Sin cambio
  de reglas compartidas ni ADR nuevo. Diff revisado y `git diff --check` PASS.
- Owner: [checklist reproducible](../README.md#validación-de-transferencias-mvp-01-datos-ficticios--aceptación-pendiente)
  pendiente. Se conservan aceptaciones anteriores sin inferencia.
- Deuda restante: MVP-01 conversiones, reversas/ajustes de apertura, edición/
  archivo de cuentas, categorías de ingreso, filtros/reportes/dashboard;
  integración de correcciones con presupuestos BL-04 de MVP-03. MVP-02 sin
  bloque PW-01–07 faltante identificado; edición avanzada/archivo de fondos y
  ciclo de grupos requieren contrato aparte. Recovery sigue MVP-05/transversal.
- Git: cambios del incremento sin staging/commit/push. Propuesta no ejecutada:
  `feat: add atomic same-currency account transfers`.
  Incluir `README.md`, `docs/{STATUS,ARCHITECTURE}.md`,
  `docs/specs/{financial-tracker,mvp}.md`,
  `server/internal/httpapi/{api.go,transfers_test.go}`,
  `server/internal/ledger/{accounts.go,transfers.go,transfers_test.go}`,
  `web/src/{api.ts,main.tsx,style.css,TransferPanel.tsx}`,
  `web/tests/e2e/{origins.spec.ts,transfers-flow.ts,transfers.spec.ts}`.
  Excluir bases, builds, screenshots/traces, sesiones y test-results.
- Siguiente salida: owner acepta el recorrido o reporta discrepancias; después
  acordar conversiones PEN/USD y su contrato/fechas/comisión/cobertura antes de
  código. No avance automático a toda la deuda ni MVP-04.

## Checkpoint anterior — MVP-03.4 implementado, 2026-12-08

- Owner confirmó aceptación manual de 03.3 y aprobó el contrato conservador
  [03.4](specs/budget-liquidity.md#034--contrato-aprobado-2026-12-08).
- Alcance: liquidez por moneda, reservas globales, cobertura compartida,
  horizonte inclusivo/vencidos y buffer versionado; no MVP-04 ni restore.
- **Modalidad B, C3/U2/R3:** UI/API/persistencia y capacidad financiera.
  Aprendizaje: saldo vs reserva vs obligación. Git de entrada limpio en `9aae21d`.
  Cambios limitados a 03.4 y aceptación de 03.3; sin staging/commit/push.
  Aceptación owner de 03.4 pendiente. 03.1/02 no se aceptan por inferencia.
- **Implementación:** `ledger/liquidity.go` lee una instantánea de proyección,
  legs, planes y buffer. Acumula con `big.Int`, JSON strings. Excluye físico
  reserved, protege todos los fondos, horizonte inclusivo por moneda con vencidos.
  Esperados atrasados no fijan horizonte ni suman dinero. Cobertura consume
  fondos una vez por vencimiento/creación; no garantiza solvencia física.
  Disponible = líquido − protegido − descubierto − buffer, incluso negativo.
- **Persistencia:** 0009 añade `liquidity_buffer_versions` append-only y usa
  `planning_writes`/`recordOnce`. Versión observada evita lost updates; replay
  precede validaciones mutables. Legacy `liquidity_buffers` preservado sin
  reinterpretarlo. Inventario futuro de recovery incluye versiones/resultados;
  upgrade/reopen no prueban backup/restore.
- **Go ejecutado:** `go test -race -count=1 ./...` PASS final; `go build ./...`,
  `go vet ./...`, `go mod verify` PASS; `gofmt -l cmd internal` vacío.
  `ledger/liquidity_test.go` cubre ejemplos aprobados (500, compartido 80/20),
  mixtos/déficit, total físico/obligaciones >int64, PEN/USD, fecha límite,
  timezone Lima al cambio de día UTC, sin horizonte, atrasados, parciales,
  cancelación y cierre a Sobrante sin retargeting implícito del compromiso.
  Buffer: validación, triggers append-only, fallo inducido sin resultado durable,
  carrera entre handles/versiones, reopen/retry original y conflicto de payload.
  `httpapi/liquidity_test.go`: Host/Origin hostil/JSON/key/importe/moneda
  rechazados sin eventos, retry y versión obsoleta. `sqlite/db_test.go`:
  upgrade desde 0008 conserva plan/replay y buffer legacy, sin foreign keys rotas.
- **Web ejecutado:** `npm test` (2) y `npm run build` PASS.
  `npx playwright test tests/e2e/liquidity.spec.ts`: **3/3 PASS**;
  suite completa final `npm run test:e2e`: **24/24 Chromium PASS**.
  Desglose mixto, competencia, horizonte inclusive/vencidos/esperados atrasados;
  lost response tras commit/reload/retry, intento no recibido rechazado por
  buffer obsoleto tras reload con campos conservados; confirmado + GET fallido
  solo lee. Origins verifica buffer/déficit/USD con compilado/Vite × IP/localhost.
  La suite heredada conserva reinicio real; buffer Go prueba reopen/retry.
- **Errores/fixes:** TDD inicial rojo por servicios ausentes. Fixture usó
  `savings` en vez del propósito existente `saving`, corregido. Conteo esperado
  de migraciones avanzó de 8 a 9. E2E inicial detectó key sintética con acento
  y consulta de historial colapsado al remontar tras fallo GET: corregidos
  fixtures/recorrido, no relajadas expectativas. Revisión del test de importes
  cambió keys inválidas a keys válidas para exigir `invalid_amount`, no cualquier
  error. Revisión UI cambió timestamp crudo por Intl/UTC y añadió foco visible
  y ancho mínimo para tabla con scroll local.
- **Skills/revisión:** domain-discovery aplicado a contrato; frontend-design
  mantiene colores #192e38/#f3f6f5/#fff/#20594a/#973d33 y tipografía existente.
  Composición: explicación/horizonte → resta visible → cobertura → buffer,
  alineación izquierda e importes tabulares; sin rediseño/fuentes/dependencias.
  ui-ux-pro-max: búsqueda local error summary/preserve input, feedback/foco
  compartidos, borrador con aviso de navegación y retry congelado.
  web-design-guidelines: revisión de `LiquidityPanel.tsx`, integración y CSS;
  labels, foco, loading/errores/éxito, tabla semántica y controles nativos.
  Capturas desktop/375px inspeccionadas, sin overflow de página.
  Límites: Chromium, sin lector de pantalla/WCAG completa/Safari/Firefox;
  sin gran volumen/virtualización, deep links financieros, proyección de saldo
  futuro o backup/restore. No servicios externos ni datos reales.
- **Checkpoint de aprendizaje:** `web/src/LiquidityPanel.tsx` →
  `GET /api/liquidity` (`httpapi/liquidity.go`) → `Liquidity` → `InTx` →
  `projectWallet` + `readPlan` → orden/cobertura → fórmula → strings JSON.
  Guardar buffer recorre `SetLiquidityBuffer` → `recordOnce` → versión/resultado
  atómicos. Para diagnosticar, contrastar moneda/hoy/horizonte, fondo explícito,
  remanente y cobertura antes de comparar disponible con patrimonio.
  Si hay `stale_buffer`, actualizar/revisar; si hay confirmación + GET fallido,
  nunca reenviar POST. Para cambiar reglas, comenzar con el caso financiero
  en `liquidity_test.go`, después HTTP/browser; no ajustar solo el texto UI.
- **DIA:** README actualiza capacidades, aceptación de 03.3, navegación y checklist
  03.4 con comandos/URLs/pasos numéricos. Dominio §6 sustituye fórmula provisional;
  spec fija contrato/BL-06/07/08, arquitectura explica snapshot y buffer;
  roadmap/MVP/STATUS distinguen implementación de aceptación pendiente.
  Sin ADR nuevo: stack/dos libros/atomicidad aprobados no cambian.
- **Owner/manual pendiente:** [checklist 03.4](../README.md#validación-de-mvp-034-datos-ficticios--aceptación-pendiente).
  Normal: 1000 líquido/300 protegido/250 obligaciones/100 cobertura/50 buffer →
  500; pago desde fondo no descuenta dos veces. Mixto 200 líquido/800 reservado/
  300 protegido/150 obligaciones/100 cobertura/50 buffer → −200.
  No garantía de pago; solo datos sintéticos. Reglas aprobadas no equivalen
  a aceptación manual de su implementación.
- **Propuesta de commit, no ejecutada:**
  `feat: add conservative liquidity reports and versioned currency buffers`.
  Incluir `README.md`, `docs/{STATUS,ARCHITECTURE,IMPLEMENTATION_ROADMAP}.md`,
  `docs/specs/{domain,budget-liquidity,mvp}.md`,
  `server/internal/httpapi/{api.go,liquidity.go,liquidity_test.go}`,
  `server/internal/ledger/{liquidity.go,liquidity_test.go}`,
  `server/internal/sqlite/{db_test.go,migrations/0009_liquidity.sql}`,
  `web/src/{api.ts,main.tsx,LiquidityPanel.tsx,style.css}`,
  `web/tests/e2e/{origins.spec.ts,liquidity-flow.ts,liquidity.spec.ts}`.
  Excluir bases, builds, sesiones, screenshots/traces y test-results.
- **Siguiente salida:** owner contrasta el checklist con observados para aceptar
  03.4 o reportar discrepancias. Solo después acordar 04.1 (cobro de esperados,
  parciales/fechas/sobrecobro/vínculo a ingreso). No avanzar automáticamente.

## Checkpoint anterior — MVP-03.3, 2026-12-08

- **Scope aprobado e implementado:** crear/consultar/editar/cancelar planes
  PEN/USD, compromisos con pagos parciales, gasto nuevo + vínculo atómico,
  vinculación de gasto existente completo a un único compromiso, rechazo de
  sobrepago y cancelación solo del remanente. Historia/versiones visibles.
  Esperados sin cobro. No 03.4, MVP-04, recurrencia, correcciones ni restore.
  [Contrato](specs/budget-liquidity.md#033--contrato-aprobado-2026-12-08).
- **Owner:** confirmó haber terminado de verificar 03.2 y autorizó continuar,
  aprobando la propuesta de reglas 03.3. Se registra 03.2 como aceptado; no
  se infiere aceptación de 03.1/02. 03.3 espera validación manual.
- **Modalidad B, C3/U2/R3:** UI/API/migración e historia/dinero. Aprendizaje:
  distinguir importe planeado, ejecutado, pendiente y cancelado. Total 100,
  pago 40 → pendiente 60; vincular no vuelve a descontar; cancelar conserva
  ejecutado 40/cancelado 60. Se mantiene arquitectura y dos libros.
- **Git:** entrada limpia en `04a0add`; sin staging, commit ni push del agente.
  Cambios limitados al incremento y documentación/aceptación de 03.2.
- **Implementación:** `plans.go` añade servicios `CreatePlan`, `UpdatePlan`,
  `CancelPlan`, `PayPlan` y lectura consistente `Plans`. 0008 añade identidad,
  revisiones y vínculos append-only; PK `event_id` evita reutilizar el gasto.
  Cada mutación comprueba versión observada y avanza revisión. Edición nunca
  reduce total por debajo de ejecutado; estados cerrados no se reabren.
  Las referencias explícitas de categoría/fondo deben coincidir con el gasto.
  Referencias archivadas conservan historia/cancelación, no nueva ejecución.
- **Recorrido de aprendizaje:** `PlansPanel` → `POST /api/plans/{id}/payments`
  → `PayPlan` → `recordOnce` / `InTx` → `recordMovementTx` (solo gasto nuevo)
  → fecha/cierre físico/propósito/ciclo → revisión + `plan_payments` → commit
  → GET. Gasto existente omite creación financiera. Revisar versión observada,
  evento, moneda y primer cierre rechazado para diagnosticar.
- **Persistencia/recovery:** se reutiliza `planning_writes` para resultados
  durables, sin cambiar replay de movimientos antiguos. Tablas legacy
  `commitments`/`expected_incomes` se preservan sin atribuirles nuevas reglas.
  Fixture upgrade desde 0007 conserva ciclo/replay y fila legacy. Inventario
  futuro de export/restore incluye planes, revisiones, vínculos y resultados;
  reopen/retry no demuestra recuperación por backup.
- **Pruebas Go ejecutadas:** `go test -race -count=1 ./...` PASS; además
  build/vet/mod verify PASS y `gofmt -l cmd internal` vacío. Casos BL-05/08:
  parciales/cierre/cancelación, gasto existente sin segundo descuento, total
  inferior a ejecutado, límite int64 exacto, moneda, referencias archivadas,
  solvencia física/fondo y atribución de ciclo conservadas, rollback inducido
  después de insertar evento/revisión, competencia por mismo plan y mismo
  evento entre planes, retry tras reapertura y conflicto de payload.
  HTTP conserva rechazo Host/Origin y añade JSON/key inválidos en todas las
  rutas nuevas. Upgrade conserva datos y foreign keys.
- **Web:** `npm test` (2) y `npm run build` PASS. E2E dirigido de planes:
  **3/3 Chromium PASS**, incluyendo respuesta perdida confirmada y no ejecutada,
  reload/retry, rechazo posterior con campos recuperados, incompatibilidad
  atómica y categoría archivada con error visible/foco.
  Suite completa final `npm run test:e2e`: **21/21 Chromium PASS**, incluyendo
  compilado/Vite × IP/localhost con pago nuevo, vínculo, cancelación y esperado
  USD. La prueba heredada mantiene reinicio real; Go prueba reopen/retry del
  pago. No equivale a aceptación manual ni backup/restore.
- **Errores/fixes:** TDD inicial rojo por servicios ausentes; primer enlace
  pasó tras incorporar el servicio. Revisión visual detectó cifras partidas
  en móvil: tabla con scroll local/foco y cifras nowrap; metadatos del historial
  separados. Revisión de errores encontró `event_id` sin control visible en
  pago nuevo y categoría ausente al vincular: ahora error en contexto visible.
  Se añadieron regresiones y restauración de campos del intento incierto que
  nunca llegó al servidor y luego se rechaza por archivo/saldo cambiado.
- **Skills/revisión:** domain-discovery para contrato e invariantes;
  frontend-design conserva paleta existente (#192e38, #f3f6f5, #fff, #20594a,
  #973d33), tipografía y composición. La jerarquía es plan → ejecución →
  historial, con formularios progresivos; sin rediseño ni nuevas fuentes.
  ui-ux-pro-max: confirmación específica del remanente, feedback/foco y datos
  conservados. web-design-guidelines: revisión de controles semánticos,
  errores, navegación con borrador y tabla móvil. Capturas 375px/desktop
  inspeccionadas; sin overflow de página. Sin dependencias ni búsquedas remotas.
  Límites: solo Chromium, sin lector de pantalla/WCAG completa/Safari/Firefox;
  sin virtualización/prueba de gran volumen ni deep links (datos fuera de URL).
- **DIA:** README añade checklist reproducible y aceptación 03.2; dominio
  incorpora reglas de planes; spec 03.3 fija contrato/rutas y pruebas;
  arquitectura describe transacción compartida; roadmap/MVP y base MVP-04
  alinean el esperado común sin adelantar su cobro. No requiere ADR nuevo:
  stack, atomicidad y dos libros no cambian.
- **Owner/manual del checkpoint:** [checklist 03.3](../README.md#validación-de-mvp-033-datos-ficticios--aceptada),
  aceptado posteriormente al iniciar 03.4.
  Base nueva sintética: 1000 → pago 40 → 960; editar total a 120; gasto 10
  existente → 950; vincular mantiene 950/ejecutado 50/pendiente 70; cancelar
  conserva ejecutado 50/cancelado 70. Esperado USD 200 no crea ingreso.
  No detectar automáticamente dos compras registradas como eventos distintos.
  Intento incierto conserva key/body en pestaña; confirmado + fallo GET solo
  consulta. Borrador no enviado no se recupera al cerrar pestaña.
- **Propuesta de commit, no ejecutada:**
  `feat: add versioned plans and atomic partial commitment payments`.
  Incluir `README.md`, `docs/{STATUS,ARCHITECTURE,IMPLEMENTATION_ROADMAP}.md`,
  `docs/specs/{domain,budget-liquidity,income-distribution,mvp}.md`,
  `server/internal/httpapi/{api.go,plans.go,plans_test.go}`,
  `server/internal/ledger/{movements.go,plans.go,plans_test.go}`,
  `server/internal/sqlite/{db_test.go,migrations/0008_plans.sql}`,
  `web/src/{api.ts,main.tsx,PlansPanel.tsx,style.css}`,
  `web/tests/e2e/{origins.spec.ts,plans-flow.ts,plans.spec.ts}`.
  Excluir bases, builds, sesiones, screenshots/traces y test-results.
- **Siguiente salida:** recoger observados del owner para aceptación 03.3.
  Solo después acordar 03.4: liquidez elegible,
  cobertura compartida, horizonte/vencidos/buffer. No avanzar automáticamente.

## Checkpoint anterior — MVP-03.2, 2026-12-08

- **Alcance aprobado e implementado:** ciclo presupuestario manual,
  cierre implícito del anterior al abrir otro, restante de fondos de gasto
  a Sobrante PEN/USD; atribución inmutable incluso con aperturas el mismo día.
  Controles explícitos/versionados de ciclo, semana y fin de semana,
  calendario configurable y controles coexistentes sin doble conteo.
  Mes calendario 03.1 sigue separado. No conversiones, reparto automático,
  03.3/03.4 ni correcciones. [Contrato](specs/budget-liquidity.md).
- **Modalidad B, C3/U2/R3:** owner resolvió ciclo manual, cierre de fondos y
  pertenencia de gastos; código cruza UI/API/migración con historia/dinero.
  Aprendizaje: separar fecha efectiva, fecha de registro y ciclo atribuido;
  recibir dinero no inicia uno y un límite no reserva fondos.
- **Git de entrada:** limpio en `main`, `c7b224f`. Sin staging/commit/push.
  Aceptación owner de 03.1 sigue pendiente; no se infiere de continuar 03.2.
- **Implementación:** `cycles.go` / `StartCycle` usa `previous_id` observado
  y `recordOnce`; una transacción abre ciclo, cierra fondos de ambas monedas
  con transferencias virtuales y persiste replay. Ahorros, patrimonio y
  Sin asignar se conservan. `wallet_order` fija orden de operaciones de igual
  fecha/timestamp. 0007 conserva resultados y orden legacy; primera apertura
  preserva saldos/cierres calendario anteriores y activa nueva política.
  Gastos/aportes retroactivos no reescriben cierres ejecutados.
- **Recorrido de aprendizaje:** `PlanningPanel` → `POST /api/cycles` →
  `StartCycle` → `recordOnce` / `InTx` → `budget_cycles` +
  `virtual_operations` / `cycle_rollovers` → `projectWallet` → commit.
  `MovementForm` → `RecordMovement` → `cycle_events`; `PeriodBudgets` agrega
  legs por ciclo/fecha/moneda con `big.Int`; total del ciclo se cuenta una vez.
  Intervalos guardados retienen calendario e identidad al cambiar el límite.
- **Pruebas Go:** `go test -race -count=1 ./...` PASS final incluyendo
  fronteras marzo–abril/diciembre–enero, Lima, ingreso sin nueva apertura,
  conservación PEN/USD/ahorro, importes superiores a int64, mismo día,
  rollback, concurrencia, restart/retry, solapamientos y calendarios.
  Incluye regresión de identidad estable tras múltiples versiones.
  `go build ./...`, `go vet ./...`, `go mod verify`: PASS;
  `gofmt -l cmd internal`: vacío. `planning_test.go` mantiene rechazos de origen/JSON/
  días inválidos y operaciones sin eventos físicos. Upgrade 0006 conserva
  límite mensual y fingerprint/resultados anteriores.
- **Pruebas web:** `npm test` (2), `npm run build`: PASS.
  `npx playwright test tests/e2e/origins.spec.ts`: 4/4 PASS tras fixes,
  con ciclos/cierre/límite semanal en compilado/Vite × IP/localhost.
  `npm run test:e2e` final: **18/18 Chromium PASS**, incluido lost-response/
  reload/retry de apertura y GET fallido después de POST confirmado sin
  repetir escritura; calendario/solapamiento y control guardado tras editar.
- **Errores/fixes:** TDD inicial rojo por servicios ausentes. El primer E2E
  extendido encontró formulario colapsado tras cambiar moneda: corregido el
  recorrido para abrirlo, sin quitar la comprobación. El cálculo esperado
  de Sobrante omitía S/ 2,50 legacy; se fijó baseline explícito y se exige
  S/ 3,25 tras sumar cierre de S/ 0,75, conservando Sin asignar S/ 0,50.
  Timeout dejó transitoriamente lock Vite; PID del test ya no existía al
  inspeccionar, sin matar procesos del owner ni usar bypass.
  Revisión detectó IDs aleatorios como representante de un control:
  ahora se usa la primera revisión, con regresión de múltiples versiones.
- **Skills/revisión:** domain-discovery para contrato; frontend-design
  preservando el diseño existente; ui-ux-pro-max para confirmación irreversible
  y feedback; web-design-guidelines para etiquetas, foco, controles y estados.
  Capturas desktop/375px inspeccionadas; sin overflow horizontal de página.
  Sin dependencias nuevas ni búsquedas remotas. No garantía WCAG completa,
  lector de pantalla, Safari/Firefox ni recuperación por backup.
- **DIA:** dominio/PW-06 y ADR-0002 actualizan cierre manual; spec 03.2
  documenta transición legacy, fechas/atribución, rutas/errores y límites.
  README contiene [checklist manual](../README.md#validación-de-mvp-032-datos-ficticios--aceptada)
  con funciones nuevas/cambiadas/disponibles, comandos/URLs, pasos y resultados.
  Arquitectura, hoja de ruta, MVP y STATUS sincronizados.
- **Diagnóstico/manual pendiente:** contrastar ciclo del evento con fecha
  efectiva y periodo consultado, no solo nombre de mes. Un rechazo al abrir
  por ciclo obsoleto se resuelve actualizando planificación; envío incierto
  conserva key/body/pestaña, confirmado + GET fallido solo reintenta lectura.
  Antes del primer ciclo los eventos históricos siguen sin atribución.
  Sin edición/archivo de ciclos ni borrado de límites; solo datos sintéticos.
- **Propuesta de commit, no ejecutada:**
  `feat: add manual budget cycles and versioned period controls`.
  Incluir `README.md`, `docs/{STATUS,ARCHITECTURE,IMPLEMENTATION_ROADMAP}.md`,
  `docs/adr/0002-ledger-model.md`,
  `docs/specs/{domain,patrimonial-wallet,budget-liquidity,mvp}.md`,
  `server/internal/httpapi/{api.go,planning_test.go}`,
  `server/internal/ledger/{accounts.go,movements.go,replay.go,wallet.go,cycles.go,cycles_test.go,periods.go}`,
  `server/internal/sqlite/{db_test.go,migrations/0007_planning_cycles.sql}`,
  `web/src/{api.ts,main.tsx,MovementForm.tsx,VirtualWallet.tsx,PlanningPanel.tsx}`,
  `web/tests/e2e/{origins.spec.ts,planning.spec.ts,planning-flow.ts}`.
  Excluir bases, artefactos, sesiones, screenshots/traces y test-results.
- **Siguiente salida:** recoger observados del owner para aceptación manual
  (checklist README); luego acordar 03.3, estados/parciales y
  vinculación a eventos. No avanzar automáticamente.

## Checkpoint anterior — MVP-03.1, 2026-12-08

- **Alcance aprobado e implementado:** categorías de gasto opcionales,
  renombrado/archivo confirmado, límites explícitos por categoría/moneda/mes,
  historial de versiones y consumo/restante con exceso sin bloqueo
  presupuestario. Sin repetición automática ni recategorización de historia.
  [Contrato aprobado](specs/budget-liquidity.md#031--contrato-aprobado-2026-12-08).
  No incluye 03.2–03.4, correcciones ni cierre completo del Tracker.
- **Modalidad B; C3/U2/R3:** UI/API/migración y dinero/historia. Aprendizaje:
  `MovementForm` → `RecordMovement` → `recordOnce` → evento con categoría;
  `BudgetPanel` → `MonthlyBudgets` → legs de gastos por fecha efectiva y
  moneda → `big.Int` → strings exactos. Un presupuesto no reserva fondos.
- **Archivos principales:** `server/internal/ledger/budgets.go`,
  `movements.go`, `accounts.go`, `replay.go`, `httpapi/api.go`, migración
  `0006_monthly_budgets.sql`, `web/src/BudgetPanel.tsx`, `MovementForm.tsx`,
  `main.tsx` y pruebas Go/E2E. El esquema conserva tablas legacy sin inventar
  vigencias; el fingerprint anterior sin categoría conserva replay.
- **Verificación Go ejecutada:** `go test -race -count=1 ./...`,
  `go build ./...`, `go vet ./...`, `go mod verify`: PASS en `server/`;
  `gofmt -l cmd internal`: vacío. Pruebas de versión/lifecycle, rechazo de
  categoría incompatible, monedas, mes efectivo en Lima, totales mayores a
  int64, rollback inducido, concurrencia, reapertura/retry y migración desde
  0005 con resultado anterior. Seguridad negativa HTTP conservada y añadida
  a las rutas nuevas; metadatos no generan eventos.
- **Verificación web:** `npm test` (2), `npm run build`: PASS. E2E dirigido
  `npx playwright test tests/e2e/budgets.spec.ts` (2): PASS. Suite completa
  final `npm run test:e2e`: **16/16 Chromium PASS**. Incluye categorías/límites/
  gasto con exceso en compilado/Vite × IP/localhost, retry tras respuesta
  perdida de categoría/límite/gasto con reload, versiones, archivo y GET
  fallido tras POST confirmado. La prueba heredada mantiene reinicio real.
- **Errores/fixes:** TDD inicial rojo por métodos ausentes. Fixtures antiguas
  adaptadas al nuevo esquema sin relajar constraints. E2E detectó etiqueta
  de edición ambigua y selectores globales de tablas/status; se separó label
  y se acotaron las aserciones a historial/confirmación, sin quitar mensajes
  accesibles. Archivo requiere confirmación explícita. Consulta usa moneda
  de su snapshot, no la selección que puede estar cambiando.
- **Skills:** domain-discovery para reglas; frontend-design conservando
  paleta/tipografía/composición existentes; ui-ux-pro-max para feedback/foco,
  y web-design-guidelines para revisión de controles/archivo/tablas.
  Screenshots desktop/móvil inspeccionados. Sin rediseño/dependencias nuevas.
  No afirmar WCAG completa: lector de pantalla, Safari/Firefox pendientes.
- **DIA:** sincronizados README (funciones, comandos y pasos sintéticos),
  dominio (políticas aprobadas), spec 03.1, Tracker (categorías parciales),
  arquitectura y STATUS; hoja de ruta/MVP distinguen entrega parcial.
  Sin ADR nuevo: stack/dos libros no cambian. Inventario de recuperación y
  fixture de upgrade añadidos; no equivalen a export/restore.
- **Owner/manual pendiente:** [checklist reproducible](../README.md#validación-de-mvp-031-datos-ficticios--aceptación-pendiente).
  Diagnóstico: comparar categoría, moneda y mes efectivo antes del saldo;
  en fallo incierto conservar key/body y pestaña; tras confirmación reintentar
  solo GET. Solo datos sintéticos. Límite no se elimina; archivo no se reactiva.
- **Git:** entrada en `main` con README/STATUS/MVP modificados y cuatro
  documentos untracked de planificación; preservados. Sin staging/commit/push.
  Propuesta: `feat: add categorized expenses and explicit monthly budgets`.
  Archivos propuestos (revisar el diff previo antes de autorizar):
  `README.md`, `docs/{STATUS,ARCHITECTURE,IMPLEMENTATION_ROADMAP}.md`,
  `docs/specs/{domain,financial-tracker,mvp,budget-liquidity}.md`,
  `server/internal/httpapi/{api.go,budgets_test.go}`,
  `server/internal/ledger/{accounts.go,movements.go,replay.go,budgets.go,budgets_test.go}`,
  `server/internal/sqlite/{db_test.go,migrations/0006_monthly_budgets.sql}`,
  `web/src/{api.ts,main.tsx,MovementForm.tsx,BudgetPanel.tsx,style.css}`,
  `web/tests/e2e/{budgets,origins,opening,form-ux}.spec.ts`.
  Excluir `docs/specs/{income-distribution,reconciliation-recovery}.md`
  (bases previas MVP-04/05, revisar por separado), bases, builds, sesiones y
  test-results. La propuesta no autoriza staging.
- **Siguiente salida:** aceptación owner de 03.1; después acordar
  solapamiento/sublímites, calendario y vigencia de
  03.2. No avanzar automáticamente al resto de MVP-03.

## Checkpoint anterior — bases MVP-03–05, 2026-12-08

- **Alcance autorizado:** preparar documentación base para desarrollar los tres
  MVP; sin código ni cambios de semántica aprobada. Modalidad B, C3/U3/R3 para
  implementación futura. Skill domain-discovery; aprendizaje: distinguir
  presupuesto, reserva, expectativa, ingreso ejecutado y reparto.
- **Entregado:** [hoja de ruta](IMPLEMENTATION_ROADMAP.md) y specs progresivas
  de [MVP-03](specs/budget-liquidity.md), [MVP-04](specs/income-distribution.md)
  y [MVP-05](specs/reconciliation-recovery.md), con criterios BL/ID/RR,
  dependencias, errores y validaciones futuras. README/MVP enlazan las bases.
- **Decisiones:** se conservan dominio y ADRs. Liquidez, periodos, parciales,
  algoritmo de distribución, corte de conciliación y formato de recuperación
  siguen pendientes; tablas existentes no aprueban sus reglas.
- **Estado real:** MVP-02 implementado, aceptación manual pendiente; Tracker
  parcial. Git de entrada limpio en `main`, `39be17f`; los cambios locales
  descritos por checkpoints previos ya estaban en commits al inspeccionar.
- **Siguiente salida:** acordar 03.1 (vigencia de presupuestos, ciclo de
  categorías y contrato preciso de categoría opcional/exceso con aviso).
  Cerrar criterios y autorización del tramo antes de código.
- **DIA:** nuevas bases y navegación/estado; sin necesidad de cambiar dominio,
  arquitectura o ADRs. Criterios y pruebas aquí son previstos, no ejecutados.
  Revisión documental y `git diff --check`; sin pruebas de aplicación en este
  incremento documental. Sin staging/commit/push; aceptación de features futuras
  no inferida de esta entrega.

## Checkpoint anterior — MVP-02, 2026-12-07

- **Implementado, pendiente de aceptación manual:** [cuentas virtuales por
  moneda](specs/patrimonial-wallet.md), aportes, liberación, reasignación, grupos,
  metas e hitos; gasto desde cualquier banco de igual moneda y cierre de
  cuentas mensuales a Sobrante. Sin asignar es global por moneda. Este checkout
  no contiene el cierre completo de MVP-01.
- **Modalidad B, C3/U2/R3.** Aprendizaje: distinguir la ubicación de los fondos
  del propósito y de la medición contra una meta. `VirtualWallet` → `Allocate`
  → `recordOnce` → fila virtual → `projectWallet`. Para un gasto se añade una
  leg física y se comprueban ambos libros antes del commit. Para diagnosticar
  un rechazo, comparar el primer cierre físico/virtual insuficiente; el mes
  de la fecha efectiva puede ser distinto del de registro.
- **Verificación reproducida:** el test heredado de fondos inicialmente no
  compilaba. Actualizado al contrato aprobado, `go test -race -count=1 ./...`,
  `go build ./...`, `go vet ./...`, `go mod verify` pasaron en `server/`;
  `gofmt -l cmd internal` sin salida. Incluye retry tras reapertura, concurrencia
  sobre una reserva legacy, moneda, gasto retroactivo, frontera de mes en Lima
  y conservación del patrimonio.
- En `web/`, `npm test` (2), `npm run build` y `npm run test:e2e` (14 Chromium)
  pasaron. El E2E encontró etiquetas ambiguas: se identificaron explícitamente
  el selector de propósito y la actividad de cada cuenta. Escenarios compilado/
  Vite × IP/localhost; respuesta de asignación perdida con reload/retry en móvil.
- **DIA:** AGENTS, README, dominio, MVP, Tracker, nueva spec, arquitectura y
  ADR-0002 sincronizados. Skills de dominio y UI aplicadas al recorrido;
  sin dependencias nuevas. Los cierres mensuales son derivados; al consultar
  se recalculan aunque la aplicación haya estado apagada.
- **Salida pendiente:** [validación manual](../README.md#validación-de-mvp-02-datos-ficticios).
  Sin acción de archivo de fondos/grupos hasta acordar su ciclo de vida. Solo
  datos sintéticos; sin restore verificado. Git: cambios locales en `main`,
  sin staging. Propuesta: `feat: add currency-wide virtual accounts and monthly surplus`.
  Incluir solo documentación, migración 0005, ledger/API, UI y pruebas de este
  incremento. Excluir bases, sesiones, builds y resultados de pruebas.

## Checkpoint anterior — movimientos de una cuenta, 2026-12-07

- **Owner:** completó sin problemas y aceptó el recorrido previo de aperturas
  y formularios. Autorizó ingresos/gastos y la especificación de los demás
  tramos hasta cerrar MVP-01. Modalidad B; C3/U2/R3 (UI, dinero e historia).
- **Implementado:** registrar ingreso/gasto en una cuenta activa, sin categoría,
  gasto desde no asignado; ver tipo, saldo exacto, fecha efectiva y registro.
  Errores conservan datos; intento incierto se recupera al seleccionar la
  misma cuenta en la misma pestaña. Confirmado + lectura fallida reintenta GET.
- **Aprendizaje:** `web/src/MovementForm.tsx` → POST en `internal/httpapi/api.go`
  → `ledger.RecordMovement` → `recordOnce` / `InTx` → evento + leg →
  `checkDailyCloses` → resultado persistido → GET. Para diagnosticar un
  rechazo retroactivo, comparar el primer cierre indicado, no solo saldo actual.
  Agrupar por día evita inventar solvencia intradía; acumulador exacto antes
  de verificar int64 al cierre. 0003 conserva claves/resultados de apertura.
- **Evidencia:** TDD inicial rojo por ausencia de `RecordMovement`. En `server/`,
  `go test -race -count=1 ./...`, `go build ./...`, `go vet ./...`,
  `go mod verify`: PASS; `gofmt -l cmd internal`: vacío. Cobertura de rechazo,
  overflow posterior, competencia por saldo, retry simultáneo, fallo inducido,
  migración desde 0002 y rechazo de origen sin escrituras.
- En `web/`: `npm test` (2), `npm run build`, `npm run test:e2e` (13 Chromium):
  PASS. Cuatro combinaciones compilado/Vite × IP/localhost con movimientos
  reales; reintento después de respuesta perdida/reinicio; GET fallido tras
  POST confirmado; foco de error y ancho móvil. Screenshot móvil inspeccionado.
  Solo Chromium; sin afirmación WCAG completa ni prueba de restauración.
- **DIA:** README (arranque, handoff), arquitectura (replay/cierres),
  [Tracker](specs/financial-tracker.md) (contrato actual, trazabilidad y
  contratos propuestos hasta FT-12), STATUS. Reglas de dominio y ADRs siguen
  vigentes. Skills: domain-discovery; frontend-design para integrar el
  formulario en detalle; ui-ux-pro-max y web-design-guidelines para errores,
  foco, etiquetas y revisión. Sin nuevas dependencias.
- **Siguiente salida:** owner contrasta el [recorrido de movimientos](../README.md#validación-manual-ingresos-y-gastos--pendiente)
  con observados. Transferencias es el siguiente tramo especificado; no
  implementadas. Cierres requieren leer el historial de la cuenta; datos solo
  sintéticos hasta restauración verificada.
- **Git:** sobre `main` con trabajo previo, nada staged. Propuesta de commit
  sobre el baseline de aperturas, pendiente de autorización:
  `feat: record account income and expenses with daily balance checks`.
  Incluir solo el delta del incremento: `README.md`, `docs/{STATUS,ARCHITECTURE}.md`,
  `docs/specs/financial-tracker.md`, `server/internal/httpapi/{api,api_test}.go`,
  `server/internal/ledger/{accounts,movements,movements_test,replay}.go`,
  `server/internal/sqlite/db_test.go`, migración `0003_movement_replay.sql`,
  `web/src/{MovementForm,forms,main}.tsx` y los tres E2E modificados.
  Revisar por separado el baseline previo aún sin commit. Excluir bases,
  artefactos, archivos de sesión y cambios previos ajenos al incremento.

## Checkpoint anterior — UX de formularios, 2026-12-07

- **Scope aprobado:** placeholders sin valores textuales iniciales, espacio de
  flechas en selects, errores/foco en contexto y separación de creación confirmada
  frente a consulta fallida. Modalidad B; C2/U2/R2. No nuevo desarrollo financiero.
- **Skills aplicadas:** ui-ux-pro-max (forms/error summary/preserve input/focus),
  web-design-guidelines (revisión de UI/accesibilidad). Instrucciones vigentes
  reutilizadas; reglas bundled releídas. frontend-design no exigió rediseño,
  paleta/fuentes/librerías nuevas. Sin búsquedas remotas ni nuevos artefactos de diseño.
- **Implementado:** nombre/importe/timezone vacíos con placeholders y labels.
  Timezone detectada es una sugerencia con botón explícito. Cero requiere `0`;
  nombre/importe se limpian solo después de creación confirmada.
- **Feedback:** field errors con aria-invalid/describedby, foco al único inválido
  o resumen enlazado para varios; errores generales junto al envío; valores
  conservados. Nombre duplicado no se borra por blur. Sin errores prematuros
  en campos vacíos no enviados.
- **Requests:** `api.ts` conserva code/field ya existentes; `forms.tsx` separa
  estados de setup, envío y lectura. Mantiene key/body de intentos inciertos;
  ante POST confirmado + GET fallido muestra éxito y reintenta solo GET.
- **Selects:** nativos, chevron SVG decorativo/pointer-events:none, espacio de
  texto/flecha y fallback nativo forced-colors; semántica/teclado conservados.
- **TDD/regresión:** test inicial reprodujo timezone prellenada en vez de vacío.
  Siete casos UX nuevos en `form-ux.spec.ts` + fixture temporal sintética.
  La secuencia de teclas del popup nativo fue dependiente de plataforma; se
  verificó typeahead nativo con teclado sin reemplazarlo por selectOption ni
  cambiar la expectativa USD.
- **Validación:** `npm test` (2), `npm run build` (TypeScript/Vite),
  `npm run test:e2e` (12 Chromium): PASS final. Suite incluye 7 UX + los 5
  existentes (UI compilada/Vite × IP/localhost, lost-response/reinicio/precisión).
  `go test -race -count=1 ./...`, `go build ./...`, `go vet ./...`: PASS.
- **Revisión visual/accesibilidad:** screenshots desktop/móvil/forced-colors
  inspeccionados; foco, labels, mensajes y ausencia de overflow comprobados.
  Contraste calculado: ayuda 4.96:1, error 6.04:1, borde 3.18:1, foco 8.11:1
  frente a fondos correspondientes. No se afirma conformidad WCAG completa:
  lector de pantalla real, Safari/Firefox y teclado móvil nativo pendientes.
- **DIA:** README (lista funcional/pruebas), Tracker (UX-01–06) y arquitectura
  actualizados; sin cambios Go/API/SQL/dependencias ni políticas financieras.
  Cambios previos y skills agregadas por el owner preservados. Sin staging/commit.
- **Siguiente paso:** owner valida UI con los pasos del README; no continuar con
  funciones financieras aquí. En una próxima sesión acordar el siguiente tramo
  del Tracker usando este checkpoint y la spec. Propuesta de commit, no ejecutada:
  `fix: improve account form input and accessible feedback`.

## Checkpoint — selección de skills en workflow, 2026-12-06

- **Scope autorizado:** incorporar en AGENTS un chequeo de skills al iniciar
  tareas o cambiar materialmente el alcance y una verificación al cierre.
- **Modalidad / C/U/R:** A; C1/U1/R1, cambio documental localizado.
  Aprendizaje: seleccionar por propósito sin cargar todo el catálogo.
- **Regla:** cargar el conjunto mínimo aplicable, respetar solicitudes explícitas,
  reutilizar instrucciones vigentes y declarar skills faltantes. Mapeo para dominio,
  diseño, exploración UX, revisión de UI y soporte/reportes de OpenCode.
- **Límites:** no amplía permisos ni sustituye E2E o aceptación owner; admite
  tareas sin skill aplicable. Sin cambios de código ni nuevas skills.
- **DIA:** AGENTS y STATUS; revisión documental y `git diff --check`.
  Verificación de aplicación de la regla en una próxima tarea pendiente;
  sin staging, commit ni push.

## Checkpoint — skills de interfaz, 2026-12-06

- **Scope autorizado:** agregar `frontend-design`, `web-design-guidelines` y
  `ui-ux-pro-max` al proyecto, sin rediseño ni cambios de aplicación.
- **Modalidad / C/U/R:** A; C2/U2/R1 por integración local de fuentes externas y
  scripts, sin modificar dinero ni datos. Aprendizaje: selección y límites de
  recomendaciones de diseño.
- **Incluido:** fuentes fijadas y licencias/atribución documentadas en README;
  UI/UX Pro Max incluye scripts, referencias y datos, no tests o validador upstream.
  Sin instaladores, hooks, dependencias de app ni archivos de diseño generados.
- **Verificado:** OpenCode detecta y carga las tres; búsquedas locales sintéticas
  de design system y React ejecutadas; SHA-256 de reglas Vercel coincide.
  La primera búsqueda sugirió contenido de marketing y fuentes externas:
  son propuestas no aceptadas, no una dirección visual aprobada.
- **Límites:** no auditoría exhaustiva de scripts/datos ni pruebas de UI;
  aceptación owner pendiente. El checkpoint previo y su validación manual
  continúan vigentes; no se autorizó el siguiente incremento financiero.
- **DIA:** README y STATUS actualizados; `.gitignore` permite solo el catálogo
  público de la skill pese a la regla general `data/`. Sin cambios a specs,
  aplicación ni ADR.
  Sin staging, commit ni push.

## Checkpoint anterior — corrección de origen y workflow, 2026-12-06

- **Scope:** corregir forbidden_origin al crear cuentas, añadir regresión E2E
  de los modos documentados y exigir checklist funcional antes de manual owner.
  C2/U2/R2; corrección local, sin nuevas operaciones ni cambios financieros.
- **Reproducido:** E2E de acceso compilado por localhost falló con HTTP 403.
  La allowlist inicial contenía solo el IP concreto del listener; el E2E anterior
  no cubría localhost ni Vite. Sin `-dev`, un POST desde Vite también debe
  rechazarse por diseño aunque GET proxied funcione.
- **Corregido:** aliases loopback exactos en el puerto efectivo; Vite opt-in en
  puerto exacto con `-dev`/`-dev-port` (5173 por defecto). Proxy conserva Origin.
  No CORS wildcard ni confianza en X-Forwarded-Host. El 403 identifica el campo
  rechazado y explica cómo arrancar el modo correcto.
- **Validación ejecutada:** `go test -race -count=1 ./...`, `go build ./...`,
  `go vet ./...`: PASS; `gofmt -l cmd internal`: vacío. `npm test` (2 tests),
  `npm run build`, `npm run test:e2e`: PASS.
- **E2E Chromium: 5/5:** original (precisión/retry/reinicio) + cuatro combinaciones
  compilado/Vite × IP/localhost. Las cuatro configuran timezone y crean una
  cuenta mediante PUT/POST reales de navegador sin interceptarlos.
- **Seguridad negativa:** tests Go mantienen rechazos de Host/Origin externo,
  null, puerto/esquema incorrectos, dev sin habilitar, metadata cross-site y
  forwarded host falso; rechazos sin escrituras financieras.
- **Workflow:** AGENTS exige E2E antes de handoff, bloqueo explícito si falla,
  listado de funciones añadidas/corregidas/disponibles, comandos/URL y pasos con
  resultados esperados antes de invitar al owner. README contiene esa lista.
- **Owner/manual:** pendiente de repetir con procesos reiniciados y el modo
  correcto. Si quedó un intento incierto, conservar key/body y reintentar desde
  la misma pestaña/URL; no borrar storage ni bases. No declarar aceptación owner.
- **DIA:** AGENTS, README, STATUS, arquitectura y Tracker actualizados; código
  limitado a configuración/guard de origen/proxy y tests. Dependencias y datos
  existentes preservados; sin staging/commit/push.

## Baseline anterior — primer recorrido ejecutable, 2026-12-03

- **Scope autorizado:** incorporar contrato e implementar timezone → cuenta/apertura
  → saldo/historial → retry/reinicio. No autorización para continuar con el resto
  del Tracker, ni staging/commit/push.
- **Modalidad / C/U/R:** B, diseño aprobado; C3/U2/R3 por UI/API/persistencia y dinero.
- **Git de entrada:** `main`, `ed1abc1`; cambios Markdown anteriores y contexto maestro
  untracked del owner preservados. Nada staged; ningún commit nuevo del agente.
- **Implementado:** contrato en spec, dominio de apertura, API, ejecutable loopback,
  React/TypeScript/Vite, migración 0002 y verificación browser real.
- **Aceptación:** automatizada para el recorrido; owner/manual y learning interactivo
  pendientes. No equivale a MVP-01 completo ni habilita uso con datos reales.

## Funcionalidad y evidencia

- Timezone IANA explícita, fecha efectiva date-only y timestamp de registro UTC.
  No cambio de timezone tras crear cuentas en este recorrido.
- Creación de cuenta y apertura (incluida cero) atómica. Saldo derivado de legs;
  apertura no es income. PEN/USD; moneda inmutable.
- Minor units int64 en Go/SQLite; strings JSON y BigInt frontend. Parsing UI con
  punto/sin miles y sin redondeo. Add/Sub detectan overflow; parsing agrupado del
  helper existente y MinInt64 formatting corregidos sin romper sus casos válidos.
- Key/payload normalizado/resultado persistidos en la misma transacción.
  Retry idéntico devuelve IDs originales; otro payload da 409. Concurrencia entre
  handles y rollback inducido comprobados.
- UI configura timezone, crea cuentas, lista, muestra detalle e historial.
  Intentos inciertos conservan key/body en sessionStorage y se congelan hasta retry.
- 0002 agrega effective_date, timezone, deduplicación, opening único y triggers
  currency/append-only. 0001 intacta; upgrade de historia sintética probado.
- Bind loopback, Host/Origin exactos, JSON estricto/acotado, CSP, sin logs de datos.
  No auth remota ni protección frente a procesos locales maliciosos.

Tests: `server/internal/{money,ledger,httpapi,sqlite}/*_test.go`,
`web/tests/money.test.mjs`, `web/tests/e2e/opening.spec.ts`. Trazabilidad parcial
FT-01/05/06/10 en [Tracker](specs/financial-tracker.md).

## Validación ejecutada

Desde `server/`:
- `go test ./...` — PASS durante construcción incremental.
- `go test -race -count=1 ./...` — PASS; integración con SQLite real.
- `go build ./...`, `go vet ./...`, `go mod verify` — PASS.
- `gofmt -l cmd internal` — sin salida tras formatear.

Desde `web/`:
- `npm install`, `npm test` — PASS; dos tests exactitud/input.
- `npm run build` — PASS, TypeScript + producción Vite.
- `npx playwright install chromium`, `npm run test:e2e` — PASS final.
- `npm audit` — 0 vulnerabilidades reportadas (no garantía de seguridad).

El E2E usa importe >Number.MAX_SAFE_INTEGER, simula respuesta perdida después de
commit, reload/retry sin duplicación, reinicio real del proceso, replay persistido,
conflicto de key, apertura cero y layout móvil sin overflow horizontal.

Hallazgos corregidos: money overflow/grouping (tests red→green); conflicto ServeMux
al montar estáticos (regresión HTTP añadida); etiquetas accesibles ambiguas
(corregidas, browser revalidado). Los tests SQLite ahora esperan dos migraciones
y proporcionan effective_date: adaptación al esquema, no relajación de expectativas.

## Límites y trabajo pendiente

- No income/expense, transfer/conversion, reversas/adjustments, edición/archivo,
  categorías/reporting, funds, budgets, commitments o distribución implementados.
- Sin export/restore: solo datos sintéticos. Close/reopen y reinicio no prueban
  crash durability ni recuperación de backups.
- `money.Neg`, PercentFloor y Rate conservan pendientes fuera de este recorrido;
  no están expuestos por sus operaciones. No declarar todo money endurecido.
- Migrar fechas legacy copia el prefijo original; no reconstruye timezone.
  Bases legacy con cuentas y sin timezone requieren revisión de onboarding;
  no se presenta como import de datos reales.
- Borrador/retry conserva estado solo en la pestaña; no prometer recuperación
  tras cerrarla/borrar storage. No recovery de drafts ni manejo de varias
  instalaciones/dispositivos.
- El ejecutable no tiene unit tests propios; arranque/shutdown se ejercen por E2E.
- Solo Chromium automatizado; accesibilidad/otros browsers y aceptación owner
  siguen pendientes.

## Handoff

- [README](../README.md): arranque real, commands y procedimiento manual.
- [Arquitectura](ARCHITECTURE.md): creada al existir flujo API/dominio/persistencia;
  no scaffolding especulativo. ADR-0001/0002 y spec sincronizados.
- DIA: docs de implementación/contrato actualizados; no nuevos agentes/skills,
  ni modificación de políticas financieras de features posteriores.
- Próximo checkpoint: owner ejecuta recorrido del README, inspecciona
  `main.tsx → api.go → CreateAccount → InTx → SQL` y confirma resultados.
  Solo después acordar el siguiente tramo (income/expense), no avanzar solo.
- Propuesta de commit, **no ejecutada**:
  `feat: add local account opening flow with exact money and idempotency`.
  Alcance: cambios previos de specs + docs + código/tests Go + nueva migración
  + fuentes/config/tests web y package-lock + .gitignore. Excluir bases, caches,
  node_modules, dist, binarios y test-results. Revisar aparte el contexto maestro
  añadido por el owner. Requiere autorización para staging/commit.
