# MVP-01 — cierre backend/API/SQLite

Contrato backend aprobado el 2026-12-08.

## Alcance y secuencia

1. Conversiones PEN↔USD con importes ejecutados y fee origen explícitos.
2. Reversas completas de income/expense/transfer/conversion y ajustes firmados
   de apertura; historia/vínculos append-only.
3. Edición de nombre/kind/liquidity y archivo físico a cero sin planes pendientes.
4. Categorías opcionales de ingreso, reutilizando el ciclo de categorías existente.
5. Historial global filtrable y reportes por moneda con saldo al corte.
6. BL-04 backend: efectos de reversas de gastos en mes/ciclo/semana/weekend.

Fuentes: [dominio](../DOMAIN.md) I1–I9 y §4–4b; [Tracker](financial-tracker.md)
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

## Exclusiones

UI nueva, reembolsos reales, reversas parciales, corrección de planes cerrados,
recategorización, distribución MVP-04, conciliación/export/restore MVP-05.

## Validación por API

Desde `server/`, con **nombre de base sintética nuevo** (no borrar otra base):

```sh
go run ./cmd/wallet -db synthetic-backend-mvp01.db -dev
```

Base API: **http://127.0.0.1:8787/api**; alias **http://localhost:8787/api**.
`-dev` permite arrancar sin compilado estático; no requiere frontend para estas
peticiones API (también habilita el origen Vite exacto documentado). En otra terminal,
estos helpers necesitan `curl` y Python 3 (solo biblioteca estándar para extraer IDs):

```sh
BASE=http://127.0.0.1:8787
api() {
  curl --fail-with-body --silent --show-error -X "$1" "$BASE$2" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: $3" --data "$4"
}
field() {
  python3 -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$1"
}
api PUT /api/settings setup '{"timezone":"UTC"}'
USD=$(api POST /api/accounts open-usd '{"name":"USD demo backend","currency":"USD","kind":"cash","liquidity":"liquid","opening":{"amount_minor":"100000","effective_date":"2026-01-01"}}' | field account_id)
PEN_RESULT=$(api POST /api/accounts open-pen '{"name":"PEN demo backend","currency":"PEN","kind":"cash","liquidity":"liquid","opening":{"amount_minor":"0","effective_date":"2026-01-01"}}')
PEN=$(printf '%s' "$PEN_RESULT" | field account_id)
OPENING=$(printf '%s' "$PEN_RESULT" | field opening_event_id)
CONVERSION_BODY="{\"source_account_id\":\"$USD\",\"destination_account_id\":\"$PEN\",\"source_currency\":\"USD\",\"destination_currency\":\"PEN\",\"source_amount_minor\":\"20000\",\"destination_amount_minor\":\"74000\",\"source_fee_minor\":\"200\",\"effective_date\":\"2026-01-02\"}"
CONVERSION=$(api POST /api/conversions conversion "$CONVERSION_BODY" | field event_id)
curl --fail-with-body --silent "$BASE/api/accounts"
curl --fail-with-body --silent "$BASE/api/events/$CONVERSION"
```

Esperado: USD **79800**, PEN **74000** minor units; un evento, tres legs con roles
source/destination/fee, tasas **3.7000/3.6634 PEN/USD**. Sin ingreso ordinario.
Repetir `api POST /api/conversions conversion "$CONVERSION_BODY"` devuelve el mismo
`event_id`, sin duplicación.

```sh
api POST "/api/events/$CONVERSION/reversals" reverse-conversion '{"reason":"Registro equivocado demo","effective_date":"2026-02-01"}'
curl --fail-with-body --silent "$BASE/api/reports?from=2026-01-01&to=2026-01-31"
curl --fail-with-body --silent "$BASE/api/reports?from=2026-02-01&to=2026-02-28"
api POST "/api/events/$OPENING/adjustments" adjust-opening '{"reason":"Apertura incompleta demo","effective_date":"2026-01-01","currency":"PEN","delta_minor":"10000"}'
CAT=$(api POST /api/categories expense-category '{"name":"Servicio backend demo","kind":"expense"}' | field category_id)
EXPENSE=$(api POST "/api/accounts/$PEN/events" expense "{\"kind\":\"expense\",\"currency\":\"PEN\",\"amount_minor\":\"3000\",\"effective_date\":\"2026-01-03\",\"category_id\":\"$CAT\"}" | field event_id)
api POST "/api/events/$EXPENSE/reversals" reverse-expense '{"reason":"Gasto duplicado demo","effective_date":"2026-02-02"}'
curl --fail-with-body --silent "$BASE/api/budgets?currency=PEN&month=2026-01"
curl --fail-with-body --silent "$BASE/api/budgets?currency=PEN&month=2026-02"
curl --fail-with-body --silent "$BASE/api/events?account_id=$PEN&category_id=$CAT"
```

Antes del ajuste, reporte enero conserva USD **79800**, fee ordinaria **200**;
febrero muestra USD **100000**, PEN **0**, corrección de fee **−200**.
Tras ajuste/gasto/reversa: PEN actual **10000**, apertura original intacta;
categoría enero consumido **3000**, febrero **−3000**. Historial filtrado contiene
original y reversa enlazados, nunca los borra.

```sh
INCOME_CAT=$(api POST /api/categories income-category '{"name":"Cobro backend demo","kind":"income"}' | field category_id)
api POST "/api/accounts/$USD/events" income "{\"kind\":\"income\",\"currency\":\"USD\",\"amount_minor\":\"1000\",\"effective_date\":\"2026-03-01\",\"category_id\":\"$INCOME_CAT\"}"
api PATCH "/api/accounts/$PEN" edit-account '{"name":"PEN backend renombrada","kind":"savings","liquidity":"reserved"}'
api POST "/api/events/$OPENING/adjustments" empty-account '{"reason":"Ajuste ficticio para verificar archivo","effective_date":"2026-02-03","currency":"PEN","delta_minor":"-10000"}'
api POST "/api/accounts/$PEN/archive" archive-account '{}'
curl --fail-with-body --silent "$BASE/api/accounts/$PEN/versions"
curl --fail-with-body --silent "$BASE/api/reports?to=2026-03-31"
```

Esperado: USD **101000**; PEN **0**, archivada, versiones de edición/archivo
consultables. El reporte conserva la cuenta y la historia. Un ingreso USD con
categoría de gasto debe dar 422 `category_kind_mismatch`; intentar otro movimiento
PEN archivado da 422 `account_archived`. Una segunda reversa con **key distinta**
da 409 `already_reversed`; misma key/body reproduce el resultado original.
Rango invertido o tipo desconocido en filtros da 422. Moneda en PATCH se rechaza.
Reiniciar el backend con la misma base y repetir las consultas: saldos/vínculos/
categorías/archivo conservados.
