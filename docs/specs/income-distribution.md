# MVP-04 · Cobros y distribución de ingresos

Estado: contrato backend aprobado al solicitar implementación de 04.1–04.3,
2026-12-08. Backend/API/SQLite implementado; aceptación owner pendiente. Modalidad B.
03.3 aporta planes `expected_income` versionados; 04.1 añade su cobro.
Fuentes: [dominio §5](domain.md), [MVP-03](budget-liquidity.md),
[billetera](patrimonial-wallet.md) y [hoja de ruta](../IMPLEMENTATION_ROADMAP.md).
El contrato siguiente sustituye el algoritmo provisional para este incremento.

## Contrato backend aprobado — 2026-12-08

- Solo API/Go/SQLite; frontend pospuesto deliberadamente hasta terminar los
  backends de los MVP. No MVP-05, restore ni datos reales.
- Cobros parciales, nueva ejecución o vínculo de ingreso completo existente a
  un solo esperado. Sin sobrecobro: editar primero el total. Fecha prevista del
  remanente no cambia automáticamente; cuenta prevista explícita debe coincidir.
  El esperado actual no admite categoría/fondo; el cobro sí admite categoría
  de ingreso opcional. Cobrar no asigna propósito ni abre ciclo.
- Fijos antes de porcentajes; prioridad ascendente, única entre reglas activas
  de cada moneda. Fijo insuficiente recibe lo restante. Porcentajes sobre una
  base común posterior a todos los fijos; suma activa <=10000 basis points.
  Floor a unidad menor; remanente Sin asignar. Ejemplo 100/20/50%/50% = 20/40/40.
- Versiones append-only por identidad, moneda inmutable, inicios estrictamente
  crecientes e intervalos derivados [desde,siguiente desde). Se admite fecha
  retroactiva explícita respecto a hoy, no insertar antes de una versión ya
  registrada. Desactivar añade versión inactiva, no borra. Revisiones observadas
  evitan lost updates. Ningún cambio reescribe un reparto.
- Una confirmación por ingreso ordinario no revertido, esperado o extraordinario;
  no conversiones/aperturas. Aportes con fecha del ingreso, sin excederlo y con
  cobertura en todos los cierres físicos/virtuales, incluidos cierres de ciclo
  persistidos. Insuficiencia no reduce la propuesta silenciosamente.
- Preview de solo lectura, sin aportes persistidos; snapshot/digest distinto de
  Idempotency-Key. Confirmación recalcula dentro de transacción; si cambia el
  snapshot, responde stale_preview y exige revisar otra propuesta.
- Reversa de cobro parcial de esperado abierto restaura pendiente y avanza
  revisión atómicamente. Esperado completado/cancelado bloquea reversa. Ingreso
  con reparto confirmado bloquea reversa (también legacy); sin liberación o
  anulación automática del reparto. Historia y vínculos permanecen.
- Rutas: POST /api/plans/{id}/collections (version_id + event_id, o account_id +
  movement); GET/POST /api/income-rules; POST /api/income-rules/{id}
  (version_id + nueva versión); POST /api/incomes/{id}/preview ({}); POST
  /api/incomes/{id}/distribution (preview_token); GET /api/distributions y
  GET /api/distributions/{id}. Mutaciones requieren Idempotency-Key.
- Importes minor-unit strings; porcentajes enteros 1..10000; fecha ISO date-only.
  Errores materiales: stale_plan, plan_closed, overcollection,
  event_already_linked, event_reversed, incompatible_income, stale_rule,
  invalid_rule, rule_conflict, already_distributed, stale_preview,
  distributed_income y errores heredados de saldo/fecha/JSON/origen/idempotencia.

## Objetivo y límites

Separar expectativa, cobro real y asignación de propósito. Solo el cobro crea
ingreso físico. La distribución es propuesta y requiere confirmación manual;
asignar no crea patrimonio (I1–I4, I6–I7, I9). Sin distribución automática,
cotizaciones, transferencias bancarias ni reglas entre monedas.

## Entregas y estados

- **04.1 · Cobro:** seleccionar esperado de MVP-03, cuenta, importe y fecha
  efectiva; registrar un ingreso una sola vez y vincularlo al esperado.
  Expectativa cancelada no se cobra como pendiente. Parciales, vínculo existente
  y cobros extraordinarios siguen el contrato aprobado.
- **04.2 · Reglas y preview:** configurar reglas a fondos de igual moneda;
  cambiar una regla crea versión con vigencia. Calcular propuesta según fecha
  efectiva del ingreso y mostrar base, orden, redondeo, asignaciones y remanente.
  Generar/consultar preview no escribe aportes.
- **04.3 · Confirmación:** revalidar ingreso, reglas, destinos y disponibilidad
  dentro de transacción; guardar reparto, versiones/snapshot y operaciones
  virtuales atómicamente. Cambios que alteran la propuesta requieren presentarla
  otra vez y nueva confirmación, no aceptar silenciosamente otro resultado.
  Reintentar confirmación exitosa devuelve el reparto original.

## Criterios de aceptación y evidencia backend

U = dominio; I = SQLite/API; E = navegador; M = owner. Las columnas históricas
indican la estrategia original. U/I implementadas abajo; E pospuesto por el
owner, M pendiente. No inferir aceptación humana de la evidencia automática.

| ID / invariantes | Resultado exigido | Verificación prevista |
|---|---|---|
| ID-01 · I3/I4 | Esperado no afecta saldo. Cobro confirmado crea un ingreso y vínculo; timeout/retry o concurrencia no crean otro. Parciales conservan restante exacto. | U/I/E/M: 04.1 |
| ID-02 · I1/I6 | Preview no cambia saldos. El ejemplo 100/20/50 %/50 % coincide exactamente con la base elegida y muestra remanente. | U/I/E/M: 04.2 |
| ID-03 · I1 | Redondear porcentajes hacia abajo a unidad menor y dejar resto sin asignar; probar importes pequeños y límites int64, sin overflow en multiplicación intermedia. | U/I: 04.2 |
| ID-04 · I7 · AC10 | Cambiar 30 % a 40 % para nueva vigencia no modifica aportes anteriores; ambas versiones y líneas ejecutadas son consultables. | U/I/E/M |
| ID-05 · I2/I4/I6 | Confirmar crea un solo reparto y aportes; patrimonio físico intacto. Fallo intermedio revierte todo. Retry tras reinicio devuelve IDs originales. | I/E/M: 04.3 |
| ID-06 · I2/I7 | Regla/destino/disponibilidad cambia después de preview: rechazo recuperable y propuesta actualizada, sin aportes parciales ni confirmación automática. | I/E/M: 04.3 |
| ID-07 · I1/I4 | Moneda incompatible, vigencia inválida, key reutilizada con otro payload o reparto duplicado: error sin nuevos aportes. Confirmaciones concurrentes no duplican. | U/I/E |

## Contrato y persistencia

Superficies implementadas: rutas del contrato anterior. Un cobro devuelve
`{version_id,event_id}`; crear/editar regla y confirmar devuelven `{id}`.
GET /api/plans añade `collections` sin reinterpretar `payments`; acciones públicas
`collection`/`correction` se identifican por vínculos, conservando los CHECK
legacy de revisiones. El esperado actual solo admite cuenta prevista, no
categoría/fondo. El ingreso nuevo sí admite categoría opcional.

Regla: `{name,currency,fund_id,kind,amount_minor,percent_bp,priority,
effective_from,enabled}`. Fixed: importe positivo y percent_bp=0; percent:
amount_minor="" y percent_bp=1..10000. Prioridad entera >=0. Enabled=false
desactiva desde su fecha; una edición añade version_id observado. GET devuelve
todas las versiones con rule_id e intervalo derivado; id de creación es también
la identidad de regla. Para editar después, ruta conserva rule_id y payload
usa el último id de versión. No reordenar prioridades silenciosamente.

Preview: `{}`; devuelve income/currency/effective_date, base porcentual, lines
con regla completa/base/importe, unassigned_minor (remanente del ingreso),
available_minor (Sin asignar global actual), executable, block_code y
preview_token. No confundir ambos remanentes. Coverage insuficiente devuelve
preview 200 con executable=false; confirmarlo devuelve 422 sin aportes. Cambio
de snapshot devuelve 409 stale_preview; ingreso revertido/archivado o ya
repartido puede ser rechazado antes por su error específico.

GET distributions devuelve snapshots ejecutados, nunca recalculados con reglas
actuales. El digest también considera estado financiero/metadata de la billetera;
puede invalidarse conservadoramente aunque los importes de líneas coincidan.

Se reutilizan `recordMovementTx`, `recordOnce` y operaciones
virtuales; ningún segundo ledger de ingresos. Migración 0011 añade
`plan_collections`, `plan_collection_reversals`, `income_rules`,
`income_rule_versions`, `income_distributions`, `income_distribution_lines`.
La tabla
legacy `expected_incomes` se conserva pero no es el objeto expuesto actualmente;
su vínculo único no representa varios cobros.
Las tablas legacy rules/distributions/lines se conservan sin reinterpretarlas;
se impide repartir/revertir un ingreso que ya tenga reparto legacy confirmado.
No reparto parcial repetible. Snapshots incluyen líneas cero, mientras solo
las líneas positivas crean operaciones virtuales. Sus vínculos de distribución
están en income_distribution_lines; virtual_operations.event_id sigue reservado
al gasto, sin debilitar sus CHECK. Los resultados usan planning_writes:
el cobro resuelve event_id desde su vínculo inmutable a la revisión durable,
también en replay, sin cambiar hashes ni contrato de idempotencia anteriores.

`money.PercentFloor` ahora devuelve error para moneda no admitida, dinero
negativo o porcentaje fuera de 0..10000; multiplicación exacta con big.Int.

## Validación y aprendizaje

Manual API disponible: esperado → cobro → preview sin cambios de patrimonio virtual
→ confirmar → consultar aportes/versiones → cambiar regla → comprobar histórico.
Checklist reproducible en README; aceptación owner pendiente.
Automatización: `ledger/income_distribution_test.go` cubre ID-01–07,
parciales/vínculos/correcciones, límites, base común, vigencias, insuficiencia
histórica, cierres, rollback, concurrencia y reopen/retry;
`httpapi/income_distribution_test.go` cubre JSON/key/Host/Origin y rutas;
`sqlite/income_distribution_test.go` upgrade desde 0010 conserva planes/hashes/
replay e integridad. `cmd/wallet/income_smoke_test.go` construye y ejecuta el
binario real, usa loopback IP/localhost sin frontend, descarta la respuesta de
confirmación, reintenta y reinicia con SQLite sintética. No simula corte de red
real ni sustituye E2E de navegador. Browser pospuesto junto al frontend.
Aprendizaje: seguir por separado
el ingreso físico y la asignación virtual; diagnosticar con fecha de cobro,
versión aplicada, base porcentual y cierres, no solo con la regla actual.
