# MVP-01 — cierre backend/API/SQLite

Contrato aprobado por el owner en esta sesión (2026-12-08). Modalidad B,
C3/U2/R3: múltiples módulos, historia financiera e integración de presupuestos.
Aprendizaje: hecho ejecutado, efecto correctivo y saldo a fecha de corte.
No autoriza UI, commits, publicación ni datos reales.

## Alcance y secuencia

1. Conversiones PEN↔USD con importes ejecutados y fee origen explícitos.
2. Reversas completas de income/expense/transfer/conversion y ajustes firmados
   de apertura; historia/vínculos append-only.
3. Edición de nombre/kind/liquidity y archivo físico a cero sin planes pendientes.
4. Categorías opcionales de ingreso, reutilizando el ciclo de categorías existente.
5. Historial global filtrable y reportes por moneda con saldo al corte.
6. BL-04 backend: efectos de reversas de gastos en mes/ciclo/semana/weekend.

Fuentes: [dominio](domain.md) I1–I9 y §4–4b; [Tracker](financial-tracker.md)
FT-01–12; [presupuestos](budget-liquidity.md) BL-04.

## Reglas acordadas

- Conversiones: cuentas activas distintas/diferentes monedas; principal y destino
  positivos, fee origen ≥0. Cobertura física y Sin asignar al cierre diario.
  Tasas derivadas half-even a cuatro decimales; nunca inferir dinero desde tasa.
- Correcciones: motivo libre obligatorio (1–500 caracteres), fecha entre original
  y hoy financiero, además de las aperturas de todas las cuentas afectadas.
  Una reversa por original; no reversas de apertura/ajuste/reversa. Se espejan
  legs, fees y uso virtual sin reescribir cierres ya ejecutados.
- Ajuste: delta firmado no nulo, moneda de apertura, vínculo explícito. Puede
  mostrar sobreasignación, nunca saldo físico negativo. Las lecturas deben
  mostrarla; no ocultarla con error genérico. Operaciones ordinarias mantienen
  las validaciones estrictas de cierres; resolver discrepancias explícitamente.
- Pago de plan abierto: reversa completa conserva el vínculo original, disminuye
  ejecutado, restaura pendiente y avanza revisión atómicamente. Plan completado
  o cancelado: reversa bloqueada (opción conservadora recomendada y aprobada).
  No se puede vincular posteriormente un gasto ya revertido.
- Cuentas archivadas no admiten nuevas operaciones ni correcciones. Archivo y
  nuevos vínculos se serializan. Historia y reportes conservan cuentas archivadas.
  Moneda inmutable; edición no modifica legs ni fechas.
  Referencias legacy pendientes (esperados/conciliaciones abiertas) también bloquean
  archivo; no se implementa su ejecución/resolución ni se inventa una migración de estado.
- Categorías: tipo compatible, renombrado/archivo sin recategorizar historia,
  sin borrado/reactivación, mismo contrato para income y expense.
- Filtros combinables: cuenta, kind, categoría, from/to inclusivos. Un evento
  se devuelve una sola vez con todas sus legs; la categoría de una reversa es
  la del original. Parámetros inválidos no se interpretan como consulta abierta.
- Reporte: saldo al cierre de `to` (hoy si se omite), flujos dentro del rango.
  PEN/USD separados, ceros explícitos; aperturas, traslados y principal de
  conversiones no son ingreso/gasto ordinario. Correcciones de ingreso/gasto/fee
  separadas, con signo; ajustes separados. Filtros kind/categoría afectan flujos,
  no el saldo físico al corte. Sin valoración en moneda común.
- BL-04: mes/semana/weekend usan fecha efectiva de cada efecto; la reversa toma
  el ciclo compatible con su propia fecha, sin cambiar atribución del original.

## Criterios y comprobación

- FT-04: USD 1000 → 200 USD/740 PEN + fee 2 USD = 798 USD/740 PEN;
  tasas 3.7000/3.6634; sin ingresos ordinarios.
- AC14/15: gasto 100 M1 y reversa M1 ⇒ neto M1 cero; reversa M2 ⇒ M1 100,
  M2 −100. Historia siempre conserva ambos.
- Apertura 100, ajuste +20 ⇒ 120; ajuste negativo sin sobregiro; sobreasignación
  visible. Archivo a cero sin referencias; edición conserva identidad.
- Pruebas exactitud/límites, fechas Lima/UTC, cierres posteriores, fallo inducido,
  carreras, reopen/retry, migración/foreign keys y seguridad negativa HTTP.
- Validación del incremento por servicios y HTTP/SQLite. Frontend no implementado
  ni prometido; E2E heredado solo es regresión de recorridos previos.

## API implementada

Todos los importes son strings de minor units. Mutaciones requieren
`Idempotency-Key` durable; replay idéntico devuelve los IDs originales, otro
payload da 409. JSON estricto: no enviar campos desconocidos.

| Ruta | Contrato |
|---|---|
| `POST /api/conversions` | `source_account_id, destination_account_id, source_currency, destination_currency, source_amount_minor, destination_amount_minor, source_fee_minor, effective_date`; 201 `{event_id}` |
| `POST /api/events/{id}/reversals` | `reason, effective_date`; 201 `{event_id}` |
| `POST /api/events/{opening_id}/adjustments` | `reason, effective_date, currency, delta_minor`; 201 `{event_id}`. Positivo sin `+`, negativo con `-`; cero rechazado |
| `PATCH /api/accounts/{id}` | `name, kind, liquidity` completos; 200 `{version_id}`. No admite currency |
| `POST /api/accounts/{id}/archive` | Objeto `{}` explícito; 200 `{version_id}` |
| `GET /api/accounts/{id}/versions` | Snapshots de cambios registrados, ordenados; no inventa metadata previa |
| `GET /api/events` | Filtros opcionales `account_id, kind, category_id, from, to`; lista de eventos únicos con todas sus legs |
| `GET /api/events/{id}` | Evento, legs/roles, vínculos correctivos en ambos sentidos y tasas de conversión con unidad |
| `GET /api/reports` | Mismos filtros; `to` por defecto hoy financiero. `accounts`, `currencies` PEN/USD y desglose `categories`; `event_count` |
| `/api/categories`, `/api/accounts/{id}/events` | Contratos existentes; ahora ingreso admite categoría compatible |

Filtros desconocidos, repetidos, vacíos o inválidos dan 422. El filtro de cuenta
selecciona eventos completos en historial; en reportes solo acumula las legs de
esa cuenta. `kind` filtra el tipo real (una reversa sigue siendo `reversal`).
Sin paginación ni prueba de gran volumen en este incremento.

En cada moneda, `income_minor`, `expense_minor`, `fee_minor` representan
actividad ordinaria, y `corrective_{income,expense,fee}_minor` efectos firmados
de reversas. `net_*` suma ambas columnas. `adjustment_minor` es el delta firmado.
`balance_minor` incluye todos los hechos hasta el corte, no solo el periodo/tipo/
categoría consultados. Metadata/nombres/archivo son actuales, no un snapshot
histórico al corte. Importes agregados pueden superar int64, siempre strings.
`overallocated` y `unassigned_minor` en Wallet/Liquidity exponen sobreasignación.
Las escrituras ordinarias exigen cierres válidos en toda la historia: una
corrección que origine déficit histórico requiere resolución explícita en ese
cierre (por ejemplo, liberación fechada), no solo un ingreso posterior.

## Evidencia

- Go: `go test -race -count=1 ./...`, build/vet/mod verify y gofmt.
- `ledger/tracker_backend_test.go`: conversiones ambos sentidos/fee cero y
  exacto, tasas half-even/MaxInt64, cierres posteriores, moneda/fechas/Lima,
  cobertura virtual, AC14/15 y BL-04 mensual/ciclo/semana/weekend, planes
  parciales/cerrados, archivo/referencias, totales >int64, rollback inducido,
  concurrencia entre handles y reopen/retry.
- `httpapi/tracker_test.go`: mutaciones/lecturas reales sobre SQLite sintética,
  JSON/keys/filtros inválidos y Host/Origin hostil sin escrituras.
- `sqlite/tracker_test.go`: upgrade desde 0009 preserva hashes/IDs/replay de
  movimientos y transferencias, foreign keys/integrity y nuevos triggers.
- E2E heredado: 28/28 Chromium, sin UI financiera nueva. No equivale a un E2E
  de conversiones/correcciones ni a aceptación owner o backup/restore.

## Exclusiones

UI nueva, reembolsos reales, reversas parciales, corrección de planes cerrados,
recategorización, distribución MVP-04, conciliación/export/restore MVP-05.
Solo datos sintéticos. Aceptación manual del owner pendiente.
