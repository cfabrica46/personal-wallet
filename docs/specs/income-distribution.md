# MVP-04 · Cobros y distribución de ingresos

03.3 aporta planes `expected_income` versionados; 04.1 añade su cobro.
Fuentes: [dominio §5](../DOMAIN.md), [MVP-03](budget-liquidity.md),
[billetera](patrimonial-wallet.md) y [hoja de ruta](../ROADMAP.md).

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
  persistidos. Insuficiencia no reduce la propuesta silenciosamente. El preview muestra también líneas de importe cero.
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

## Criterios de aceptación

U = dominio; I = SQLite/API; E = navegador; M = owner.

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

Un reparto conserva todas las líneas del snapshot, incluso cero; solo las positivas crean operaciones virtuales. Se respetan los repartos legacy confirmados y los IDs originales en replay.

## Validación por API

Desde `server/`, elegir **un nombre de base sintética nuevo**, sin borrar otra:

```sh
go run ./cmd/wallet -db synthetic-income-04-demo.db -dev
```

Base API **http://127.0.0.1:8787/api**, alias **http://localhost:8787/api**.
No requiere frontend ni npm; `-dev` permite arrancar sin UI compilada.
En otra terminal, ejecutar Python 3 (solo biblioteca estándar). Si se repite
el recorrido completo, usar otra base nueva; no borrar bases ni cambiar keys
para resolver resultados inciertos.

```python
import json
import urllib.request
import urllib.error

BASE = "http://127.0.0.1:8787"

def api(method, path, body=None, key="", status=200):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(BASE + path, data=data, method=method,
        headers={"Content-Type": "application/json", "Idempotency-Key": key})
    try:
        response = urllib.request.urlopen(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        result = json.load(response)
        assert response.status == status, (path, response.status, result)
        return result

api("PUT", "/api/settings", {"timezone": "UTC"}, "m04-setup")
a = api("POST", "/api/accounts", {
    "name": "Caja MVP04 demo", "currency": "PEN", "kind": "cash",
    "liquidity": "liquid",
    "opening": {"amount_minor": "0", "effective_date": "2026-01-01"}
}, "m04-account", 201)["account_id"]
fund = api("POST", "/api/funds", {
    "name": "Ahorro MVP04 demo", "currency": "PEN", "purpose": "saving"
}, "m04-fund", 201)["fund_id"]
p = api("POST", "/api/plans", {
    "kind": "expected_income", "currency": "PEN", "description": "Cobro demo",
    "amount_minor": "10000", "date": "2026-01-02", "account_id": a
}, "m04-plan", 201)["id"]
movement = {"kind": "income", "currency": "PEN",
            "amount_minor": "4000", "effective_date": "2026-01-02"}
collect = {"version_id": p, "account_id": a, "movement": movement}
c = api("POST", f"/api/plans/{p}/collections", collect, "m04-collect", 201)
assert api("POST", f"/api/plans/{p}/collections",
           collect, "m04-collect", 201) == c
plan = next(x for x in api("GET", "/api/plans") if x["id"] == p)
assert (plan["executed_minor"], plan["remaining_minor"]) == ("4000", "6000")
assert plan["date"] == "2026-01-02" and not plan["payments"]
print("1. Cobro parcial: ingreso unico 4000; esperado pendiente 6000.")

fixed = {"name": "Fijo demo", "currency": "PEN", "fund_id": fund,
         "kind": "fixed", "amount_minor": "800", "percent_bp": 0,
         "priority": 1, "effective_from": "2026-01-01", "enabled": True}
rule = api("POST", "/api/income-rules", fixed, "m04-fixed", 201)["id"]
for priority in (2, 3):
    api("POST", "/api/income-rules", {
        "name": f"Porcentaje demo {priority}", "currency": "PEN", "fund_id": fund,
        "kind": "percent", "amount_minor": "", "percent_bp": 5000,
        "priority": priority, "effective_from": "2026-01-01", "enabled": True
    }, f"m04-percent-{priority}", 201)
wallet_before = api("GET", "/api/wallet/PEN")
preview = api("POST", f"/api/incomes/{c['event_id']}/preview", {})
assert [x["amount_minor"] for x in preview["lines"]] == ["800", "1600", "1600"]
assert preview["executable"] and preview["unassigned_minor"] == "0"
assert api("GET", "/api/wallet/PEN") == wallet_before
confirmation = {"preview_token": preview["preview_token"]}
d = api("POST", f"/api/incomes/{c['event_id']}/distribution",
        confirmation, "m04-confirm", 201)["id"]
assert api("POST", f"/api/incomes/{c['event_id']}/distribution",
           confirmation, "m04-confirm", 201)["id"] == d
original = api("GET", f"/api/distributions/{d}")
wallet = api("GET", "/api/wallet/PEN")
assert wallet["physical_minor"] == "4000" and wallet["unassigned_minor"] == "0"
print("2. Preview sin cambios; reparto unico 800/1600/1600; fisico 4000.")

income = api("POST", f"/api/accounts/{a}/events", {
    "kind": "income", "currency": "PEN",
    "amount_minor": "6000", "effective_date": "2026-01-03"
}, "m04-existing", 201)["event_id"]
api("POST", f"/api/plans/{p}/collections", {
    "version_id": c["version_id"], "event_id": income
}, "m04-link", 201)
wallet = api("GET", "/api/wallet/PEN")
assert wallet["physical_minor"] == "10000" and wallet["unassigned_minor"] == "6000"
old_preview = api("POST", f"/api/incomes/{income}/preview", {})
api("POST", f"/api/income-rules/{rule}", dict(fixed,
    version_id=rule, amount_minor="1200", effective_from="2026-01-03"
), "m04-edit-rule", 201)
error = api("POST", f"/api/incomes/{income}/distribution", {
    "preview_token": old_preview["preview_token"]
}, "m04-stale", 409)
assert error["error"]["code"] == "stale_preview"
fresh = api("POST", f"/api/incomes/{income}/preview", {})
assert [x["amount_minor"] for x in fresh["lines"]] == ["1200", "2400", "2400"]
assert api("GET", f"/api/distributions/{d}") == original
error = api("POST", f"/api/events/{c['event_id']}/reversals", {
    "reason": "Correccion sintetica", "effective_date": "2026-01-03"
}, "m04-block-reversal", 409)
assert error["error"]["code"] == "distributed_income"
print("3. Vinculo sin duplicar; regla nueva 1200/2400/2400; historico intacto.")
print("4. Preview obsoleto y reversa repartida rechazados sin aportes nuevos.")
print("Reparto para revisar tras reinicio:", d)
print("Historial:", BASE + "/api/distributions")
```

Esperado: cuatro mensajes numerados sin errores; importes en unidades menores.
El segundo ingreso queda **sin confirmar reparto**: solo existe el primero;
patrimonio 10000, fondo 4000, Sin asignar 6000. Consultar
`http://localhost:8787/api/plans` y `/api/distributions`: esperado completado,
dos cobros y snapshot original. Detener/reiniciar backend con el mismo comando
y consultar de nuevo: IDs, saldos y snapshots deben persistir. No repetir todo
el script sobre esa base (la edición ya cambió el preview).
