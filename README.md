# Personal Wallet

Registro financiero personal, web-first, single-user y local. No ejecuta pagos
ni conecta bancos. **Recorridos ejecutables:** timezone → cuenta con apertura →
ingresos/gastos → saldo e historial por cuenta → retry y reinicio. La
[billetera patrimonial](docs/specs/patrimonial-wallet.md) organiza ese mismo
dinero en cuentas virtuales por moneda.

**Solo evaluación con datos sintéticos.** MVP-03.1 añade categorías de gasto y
presupuestos mensuales explícitos; 03.2 añade ciclos manuales y controles
semanales/fin de semana. MVP-03.3 añade compromisos/esperados versionados,
pagos parciales y vínculo a gastos existentes sin duplicarlos.
MVP-03.4 añade liquidez conservadora, cobertura compartida de obligaciones,
horizonte inclusivo y buffer por moneda, sin mover dinero al consultar/configurar.
Iniciar otro ciclo cierra los fondos de gasto a
Sobrante; un ingreso o cambio de mes no lo hace tras activar ciclos.
MVP-01 incorpora transferencias físicas de igual moneda, con confirmación,
contraparte en ambos historiales y reintentos sin duplicación.
**Backend/API/SQLite:** conversiones/comisiones, reversas/ajustes de apertura,
edición/archivo físico, categorías de ingreso, historial global y reportes por
moneda están implementados, incluido BL-04 backend. [Contrato y rutas](docs/specs/tracker-backend.md).
**Todavía sin UI nueva** para estas capacidades: el dashboard visual y el
recorrido integrado siguen pendientes. Tampoco hay backup/restore.
El recorrido no equivale a MVP-01 completo. [Checkpoint](docs/STATUS.md).

**MVP-04 backend/API/SQLite:** cobros parciales/vínculos de ingresos, reglas
versionadas, preview de base común y confirmación atómica del reparto.
Frontend deliberadamente pospuesto hasta terminar los backends de los MVP;
no usar la UI anterior para estas novedades. MVP-05 no incluido.
[Contrato](docs/specs/income-distribution.md) ·
[Validación por API](#validación-backend-mvp-04--aceptación-pendiente).

## Arranque local

Requisitos verificados: Go 1.26.8, Node 22.15.1 y npm 11.6.4. SQLite es pure Go;
no se requiere Docker, servicio remoto ni SQLite CLI.

Desde la raíz, construir la UI:

```sh
cd web
npm ci
npm run build
```

Después, en otra terminal desde la raíz:

```sh
cd server
go run ./cmd/wallet -db synthetic.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**. El backend sirve `../web/dist` por defecto.
`Ctrl+C` detiene el proceso; repetir el comando reutiliza la misma base. La base
y sus archivos WAL/SHM están excluidos de Git. No usar rutas de datos reales.

Desarrollo con hot reload, dos terminales:

```sh
# Terminal 1, desde server/
go run ./cmd/wallet -db synthetic.db -dev
# Terminal 2, desde web/
npm run dev
```

Abrir **http://127.0.0.1:5173** o **http://localhost:5173** (Vite proxy).
**El backend debe arrancarse con `-dev` si se usa Vite**: sin ese flag los GET
proxied pueden funcionar pero los POST/PUT se rechazan por origen, intencionalmente.
Reiniciar procesos tras cambiar configuración; no borrar bases ni storage para
resolver un 403.

Bind loopback y allowlist de aliases/puertos exactos, sin CORS wildcard. `-addr`
y `-static` cambian puerto local/directorio. Para otro puerto de Vite se requiere
`-dev -dev-port PUERTO` coincidente; nunca se habilitan todos los puertos locales.
`WALLET_API_TARGET` en el entorno de Vite permite apuntar al backend local de prueba
cuando no usa 8787 (default `http://127.0.0.1:8787`); no reescribe el Origin del navegador.
No exponer en LAN/Internet. Otros procesos locales siguen siendo parte del entorno
de confianza; esto no es protección frente a malware local.

## Validación automática

Desde `server/`:

```sh
go test ./...
go test -race -count=1 ./...
go build ./...
go vet ./...
go mod verify
gofmt -l cmd internal
```

Desde `web/`:

```sh
npm test
npm run build
npx playwright install chromium
npm run test:e2e
npm audit
```

El E2E compila el servidor en un directorio temporal, usa SQLite sintética,
abre Chromium, pierde una respuesta ya confirmada, reintenta, reinicia el proceso
y verifica precisión mayor a Number.MAX_SAFE_INTEGER. Limpia sus procesos/datos.
Además ejecuta creación desde UI compilada y Vite real/proxy, por `127.0.0.1`
y `localhost`, usando puertos temporales aislados para no interferir con tus procesos.
Los screenshots/traces quedan ignorados en `web/test-results/`.
Audits sin hallazgos no prueban seguridad completa.

## Validación manual: ingresos y gastos — pendiente

### Validación backend MVP-04 — aceptación pendiente

**Nuevo:** cobros parciales de esperados, vínculo de ingreso existente sin
duplicarlo, reglas fijas/porcentuales versionadas, preview sin aportes y reparto
confirmado con snapshot histórico. **Extendido:** estados de planes, liquidez,
archivo por referencias y reversas contemplan cobros; ingreso repartido bloquea
reversa sin liberar fondos. No corrección visual/frontend.
**También disponible/en regresión:** aperturas, ingresos/gastos/categorías,
transferencias/conversiones, fondos/ciclos, presupuestos, compromisos y reportes.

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

**Automatización ejecutada:** desde `server/`,
`go test -race -count=1 ./...`, `go build ./...`, `go vet ./...`,
`go mod verify`; `gofmt -l cmd internal` sin archivos. El smoke
`go test ./cmd/wallet -run TestIncomeBackendExecutableRestart -count=1 -v`
construye/ejecuta el binario, prueba IP/localhost, descarta respuesta exitosa,
reintenta y reinicia SQLite sintética. Pruebas nuevas cubren ID-01–07,
rollback/concurrencia, fechas, límites y upgrade desde 0010; evidencia en STATUS.

**Diagnóstico/aprendizaje:** `CollectPlan` → `recordMovementTx` → revisión/vínculo;
`PreviewDistribution` → reglas vigentes → proyección de cierres con aportes
simulados → `ConfirmDistribution` → snapshot/operaciones/resultado atómico.
Comparar fecha del ingreso, versión/intervalo, base y primer cierre insuficiente;
no solo saldo actual. Preview token no sustituye Idempotency-Key. Respuesta
incierta: misma key/body; confirmado + GET fallido: solo repetir GET.

**Excluidos/límites:** UI y browser E2E nuevos, MVP-05, restore, reversas de
esperados cerrados/ingresos repartidos, anulación de reparto, split de un ingreso
entre esperados y reparto repetible. Sin prueba de gran volumen ni auth remota.
Prioridades activas únicas; nuevas vigencias estrictamente crecientes por regla;
no insertar una revisión anterior a otra ya programada. Solo datos sintéticos.
El smoke no simula un corte real de red ni prueba recuperación por backup.
Aceptación owner pendiente; agente/tests no la sustituyen.

### Validación backend MVP-01 por API — aceptación pendiente

**Nuevo:** conversiones PEN↔USD/fees; reversas completas; ajustes de apertura;
edición/archivo de cuentas; categoría de ingresos; filtros/reportes al corte.
**Corregido:** consumo mensual/ciclo/semana/weekend aplica reversas (BL-04);
saldo/historial acumulan exactamente y agrupan legs por evento, sin duplicarlo
por fee. Wallet/Liquidity exponen sobreasignación explícita de un ajuste.
**Regresión disponible:** setup, aperturas, ingresos/gastos, transferencias,
fondos/asignaciones, categorías/presupuestos, ciclos, planes/pagos y liquidez.
No usar la UI anterior para operar estas novedades: solo API en este incremento.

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

**Diagnóstico/aprendizaje:** `httpapi/tracker.go` → `Convert`/`Reverse`/
`AdjustOpening` → `recordOnce` → evento/legs/propósitos → cierres/proyección →
resultado/commit → `GlobalEvents`/`Reports`. Comparar primer cierre afectado,
moneda, periodo efectivo, original/reversa y versión del plan, no solo saldo actual.
Reversa de pago parcial restaura pendiente y avanza revisión; pago de plan
completado/cancelado se bloquea. No probarlo por una UI aún no integrada.
Un ajuste puede dejar `overallocated:true` y Sin asignar negativo; resolver
explícitamente en el cierre afectado (por ejemplo, liberación fechada de fondo).

**Automatización:** Go race/build/vet/mod verify PASS; gofmt sin archivos;
`npm test` (2), build y E2E heredado **28/28 Chromium PASS**. Los casos nuevos
se verifican en servicios/API/SQLite, no en UI nueva. Detalle en
[STATUS](docs/STATUS.md) y [contrato](docs/specs/tracker-backend.md).
**Excluidos/límites:** frontend/dashboard visual, correcciones de planes cerrados,
refunds, reversas parciales, recategorización, MVP-04/05, export/restore;
sin paginación/volumen grande, Safari/Firefox ni auditoría WCAG nueva.
Solo datos sintéticos. Aceptación owner pendiente; ejecutar tests no la sustituye.

### Validación de transferencias MVP-01 (datos ficticios) — aceptación pendiente

**Nuevo:** registrar transferencias físicas PEN/PEN o USD/USD, revisar resumen,
confirmar débito/crédito atómicos y consultar contraparte/referencia común en ambos
historiales. Se conserva el envío incierto tras reload en la misma pestaña;
éxito con GET fallido permite reintentar solo consulta.
**Funciones previas corregidas:** ninguna. Se amplía el historial sin cambiar
eventos existentes. **También en alcance de regresión:** aperturas, ingresos/
gastos, fondos/asignaciones, categorías/presupuestos, ciclos, planes y liquidez.

Desde la raíz, construir:

```sh
cd web
npm ci
npm run build
```

Otra terminal desde la raíz:

```sh
cd server
go run ./cmd/wallet -db synthetic-transfers-01.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**.
Para Vite, detener el backend y arrancar desde `server/`:
`go run ./cmd/wallet -db synthetic-transfers-01.db -dev`; en otra terminal desde
`web/`, `npm run dev`. Abrir **http://127.0.0.1:5173** o
**http://localhost:5173**. No dos backends sobre la misma base ni datos reales.

En base sintética nueva, usar **hoy mostrado por la aplicación**:

1. Confirmar `Etc/UTC`. Crear Origen traslado demo, PEN, Líquida, apertura
   `1000`; Destino traslado demo, PEN, Reservada, apertura `500`.
2. En **Transferencias entre cuentas**, seleccionar esas cuentas como origen
   y destino, importe `300`, fecha hoy. Pulsar **Revisar transferencia**.
   Resumen: sale S/ 300 de Origen y entra S/ 300 en Destino. Los saldos siguen
   1000/500; aún no se ha registrado nada. **Volver a editar** conserva campos.
3. Revisar otra vez y **Confirmar transferencia**. Mensaje de éxito, Origen
   **700**, Destino **800**; patrimonio/Sin asignar **1500**. En ambos historiales
   hay una apertura y una transferencia, con signos opuestos, contraparte y
   misma referencia. No aparece ingreso ni gasto.
4. Consultar liquidez PEN: dinero líquido/disponible **700**, reservado físico
   **800** (sin fondos/obligaciones/buffer). El traslado no cambia patrimonio,
   pero sí la clasificación del dinero líquido.
5. Intentar transferir `701`: revisión posible, confirmación rechazada por
   cierre negativo. Importe/fecha/cuentas conservados, error enfocado;
   los saldos siguen 700/800. Probar `0` o `1.001`: error sin transferencia.
6. Crear Fondo ahorro demo PEN de ahorro continuo y asignarle `1500` desde
   Sin asignar hoy. Transferir `100` de Origen a Destino: **600/900**, fondo
   **1500**, Sin asignar **0**. No requiere dinero sin asignar ni mueve el fondo.
7. Crear cuenta USD con apertura `0`: no aparece como destino de un origen PEN.
   No se puede seleccionar la misma cuenta como origen/destino.
8. Reiniciar backend con la misma base: saldos 600/900, referencias, fondo y
   dos transferencias por cuenta conservados. Revisar teclado y ancho móvil.

Diagnóstico: comparar moneda y ambas aperturas; un rechazo retroactivo indica
la cuenta y el primer cierre afectado, que puede ser posterior al día elegido.
Tras envío incierto: conservar pestaña/URL y **Reintentar transferencia pendiente**,
sin borrar almacenamiento/base. Tras confirmación + fallo GET: **Reintentar
consulta de transferencia**, nunca otro POST. El borrador no enviado se pierde
al cerrar pestaña, con advertencia de navegación.

**Validación automática ejecutada:** desde `server/`,
`go test -race -count=1 ./...`, `go build ./...`, `go vet ./...`,
`go mod verify` PASS; `gofmt -l cmd internal` vacío. Desde `web/`,
`npm test` (2), `npm run build` y `npm run test:e2e` (**28/28 Chromium**) PASS.
Cuatro tests nuevos cubren transferencias, incertidumbre/reload/retry, lectura
fallida tras confirmación, USD exacto con todo asignado y teclado. La matriz
origins añade transferencia/reinicio/replay en compilado/Vite × IP/localhost.
Capturas 375px/desktop inspeccionadas; sin lector de pantalla, auditoría WCAG
completa, Safari/Firefox ni gran volumen. Detalle en [STATUS](docs/STATUS.md).
**Excluidos:** conversiones, comisiones, correcciones, edición/archivo de cuentas,
dashboard completo, cobros/reparto MVP-04 y backup/restore. Solo datos sintéticos.
Aceptación manual pendiente; pruebas del agente no equivalen a aceptación del owner.

### Validación de MVP-03.4 (datos ficticios) — aceptación pendiente

**Nuevo:** panel Liquidez y capacidad de gasto PEN/USD; desglose por cuentas
líquidas/reservadas, todos los fondos protegidos, cobertura no reutilizable,
compromisos dentro/fuera del horizonte, vencidos, esperados atrasados y buffer
no negativo con historial/versiones/retry. **Funciones previas corregidas:**
ninguna; no cambia la autorización de gastos ni los saldos.
**También en scope de regresión:** setup, aperturas, ingresos/gastos, billetera,
categorías/presupuestos, ciclos/cierres y planes/pagos de 03.3 (ya aceptado).

Desde la raíz, construir:

```sh
cd web
npm ci
npm run build
```

Otra terminal, desde la raíz:

```sh
cd server
go run ./cmd/wallet -db synthetic-liquidity-03.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**.
Alternativa Vite: detener ese backend; desde `server/`,
`go run ./cmd/wallet -db synthetic-liquidity-03.db -dev`; otra terminal desde
`web/`, `npm run dev`. Abrir **http://127.0.0.1:5173** o
**http://localhost:5173**. No dos backends sobre la misma base ni datos reales.

En base sintética nueva, usar **hoy de la aplicación**:

1. Confirmar `Etc/UTC`; crear Caja liquidez demo PEN, clase **Líquida**, saldo
   `1000`, apertura hoy. Liquidez muestra S/ 1.000 disponibles, buffer cero.
2. Crear Fondo servicio demo PEN, **Ahorro continuo**; distribuir `300` desde
   Sin asignar, hoy. Liquidez: líquido 1000, protegido 300, disponible 700.
3. Crear compromiso Servicio cubierto demo `100`, hoy, Fondo servicio demo.
   Crear Otro servicio demo `150`, hoy, sin fondo. No registrar pagos.
   Liquidez: compromisos 250, cobertura 100, descubierto 150, disponible 550.
4. En **Nuevo buffer (PEN)** guardar `50`: disponible **S/ 500**. Saldo físico
   permanece 1000; fondo 300; historial del buffer contiene una versión.
5. Guardar buffer vacío o `1.001`: error junto al campo/foco y datos conservados;
   el buffer vigente sigue 50. Guardar `600`: **déficit S/ −50**, no cero.
   Guardar de nuevo `50`: disponible 500 e historial con tres versiones.
6. Crear ingreso esperado PEN `9000`, fecha hoy, sin cuenta prevista.
   Crear compromiso Futuro demo `20` con fecha mañana. Horizonte hoy inclusive:
   los dos compromisos de hoy participan; Futuro demo aparece fuera; disponible
   sigue 500. El esperado no suma dinero. Cambiar su fecha a ayer: advertencia
   de atrasado y sin próximo horizonte; se incluye Futuro demo, disponible 480.
7. Volver el esperado a hoy. Pagar `40` del Servicio cubierto demo desde Caja,
   con Fondo servicio demo, hoy. Físico 960, fondo 260, pendiente 60,
   cobertura 60, disponible **500**: no se cuenta dos veces la reserva.
   Cancelar Otro servicio demo: disponible **650**. No registrar otro gasto.
8. Cambiar **Moneda de liquidez** a USD: cifras cero, sin planes PEN ni buffer
   PEN. Volver a PEN: 650 y buffer 50. Reiniciar backend con la misma base:
   buffer/historial y planes conservados; seleccionar Caja confirma saldo 960.
9. Caso compartido opcional en base nueva: líquido 1000, fondo ahorro 100;
   compromisos 80 y 70 con ese fondo, misma fecha/creados en ese orden.
   Cubiertos 80/20, descubierto 50; sin buffer disponible **850**.
10. Caso mixto opcional en otra base nueva: cuenta líquida 200 y reservada 800,
    fondo ahorro 300; compromiso 100 con fondo + 50 sin fondo; buffer 50.
    Líquido 200, reservado físico excluido 800, protegido 300, descubierto 50:
    **déficit −200**. No inferir qué banco respalda el fondo.

Diagnóstico: contrastar moneda, fecha financiera/horizonte, remanentes y fondo
explícito; la cobertura se ordena por vencimiento/creación, no por nombre.
Al iniciar otro ciclo el fondo de gasto pasa a Sobrante: no se cambia
silenciosamente el fondo previsto del compromiso. Cobertura no es solvencia.
Ante `stale_buffer`, **Actualizar liquidez**, revisar y guardar. Envío incierto:
misma pestaña/URL → **Reintentar buffer pendiente**, sin borrar storage/base.
Guardado confirmado + fallo GET → **Reintentar consulta de liquidez**, solo GET.
Borrador no enviado no se recupera al cerrar pestaña.

**Automatización ejecutada:** desde `server/`, `go test -race -count=1 ./...`,
`go build ./...`, `go vet ./...`, `go mod verify` PASS; `gofmt -l cmd internal`
sin salida. Desde `web/`, `npm test` (2), `npm run build` y
`npm run test:e2e` (**24/24 Chromium**) PASS. Resultados/límites en
[STATUS](docs/STATUS.md).
El E2E dirigido ejercita las cuentas mixtas/cobertura, horizonte, respuesta perdida
con reload/retry, intento no recibido luego obsoleto y POST confirmado + GET
fallido. Origins añade buffer/déficit/USD en compilado/Vite × IP/localhost.
**Excluidos:** cobro/reparto MVP-04, proyección futura/histórica, garantía de pago,
prioridades configurables, correcciones, transferencias/conversiones y restore.
Solo Chromium; sin garantía WCAG completa/lector de pantalla/Safari/Firefox.
Implementación y pruebas del agente no sustituyen aceptación manual del owner.

### Validación de MVP-03.3 (datos ficticios) — aceptada

Owner confirmó la verificación/aceptación el 2026-12-08. Pasos conservados como
recorrido reproducible y de regresión; no implica aceptación de 03.1/02.

**Nuevo:** crear/consultar/editar compromisos e ingresos esperados PEN/USD;
historial de revisiones, pagos parciales, registro atómico de gasto + vínculo,
vínculo de un gasto existente completo a un único compromiso y cancelación
confirmada solo del remanente. No reserva dinero al crear un plan.
**Correcciones de funciones previas:** ninguna; se comparte el cuerpo de
validación de movimientos existente, sin cambiar su contrato.
**También disponible/en regresión:** timezone, aperturas, ingresos/gastos,
categorías, límites mensuales, ciclos/controles, fondos/aportes/metas, historial
y retry. 03.2 fue aceptado por el owner; no implica aceptación de otros tramos.

Desde la raíz, construir:

```sh
cd web
npm ci
npm run build
```

En otra terminal desde la raíz:

```sh
cd server
go run ./cmd/wallet -db synthetic-plans-03.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**.
Para Vite, detener ese backend y arrancar desde `server/`
`go run ./cmd/wallet -db synthetic-plans-03.db -dev`; en otra terminal desde
`web/`, `npm run dev`. Abrir **http://127.0.0.1:5173** o
**http://localhost:5173**. No usar datos reales ni dos backends sobre esta base.

En base sintética nueva, usar **hoy mostrado por la aplicación**:

1. Confirmar `Etc/UTC`; crear Caja planes demo PEN con apertura `1000`, hoy.
   Patrimonio/saldo/Sin asignar S/ 1.000.
2. En **Compromisos e ingresos esperados → Crear plan**, crear compromiso
   Servicio demo, PEN, total `100`, fecha prevista hoy. Dejar categoría/fondo
   sin restricción. Esperado: pendiente S/ 100, ejecutado cero; saldo S/ 1.000.
3. En **Pagar o vincular gasto**, modo Registrar gasto nuevo, Caja planes demo,
   importe `40`, hoy, origen Sin asignar/sin categoría/ciclo Automático.
   Esperado: un solo gasto, saldo S/ 960, ejecutado S/ 40, pendiente S/ 60, Parcial.
4. En **Editar plan**, cambiar total a `120` y guardar: pendiente S/ 80,
   saldo S/ 960 intacto; historial contiene creación, pago y edición.
5. En el formulario normal de Caja registrar gasto `10`, hoy, Sin asignar y
   sin categoría. Saldo S/ 950. Volver al plan: modo **Vincular gasto existente**,
   Caja planes demo y ese gasto de S/ 10; vincular. Saldo sigue S/ 950; siguen
   existiendo solo dos gastos; ejecutado S/ 50, pendiente S/ 70.
6. Editar total a `49`: rechazo con foco en el importe y datos conservados;
   total sigue S/ 120, pendiente S/ 70, sin movimientos nuevos.
7. **Cancelar remanente → Conservar plan** no modifica nada. Repetir y confirmar:
   Cancelado, pendiente cero, cancelado S/ 70, ejecutado S/ 50 y saldo S/ 950.
   Historial mantiene ambos vínculos y todas las versiones. No se reabre.
8. En **Plan a gestionar**, elegir Crear un plan nuevo; tipo Ingreso esperado,
   USD, descripción Cobro demo, total `200`, fecha prevista hoy o futura, sin
   cuenta prevista. Esperado: US$ 200 pendientes, sin botón de cobro/pago y
   patrimonio PEN S/ 950 intacto. Editar fecha o cancelar no altera saldos.
9. Reiniciar backend con la misma base: consultar los planes e historial,
   seleccionar Caja y comprobar S/ 950 y dos gastos, sin ingresos por el esperado.

Diagnóstico: comparar moneda, versión observada, total/ejecutado/pendiente y
evento vinculado, no solo saldo. Una referencia explícita de categoría/fondo
debe coincidir con el gasto; si está archivada, editar el plan para usar una
activa o quitar la restricción. Vincular nunca recategoriza ni cambia de ciclo.
Un gasto vinculado ya no aparece como candidato para otro compromiso.
Dos compras registradas con keys distintas no se reconocen automáticamente
como el mismo hecho: esta protección cubre retry y reutilización del evento,
no deduplicación semántica de compras.

Ante envío incierto, mantener pestaña/URL y usar **Reintentar plan pendiente**,
sin borrar storage/base. Tras éxito + consulta fallida usar
**Reintentar consulta de planes**, solo GET. Ante `stale_plan`, **Actualizar
planes** y revisar los valores actuales antes de preparar otra operación.
Borradores no enviados se pierden al cerrar la pestaña; se advierte al navegar.

**Validación automática ejecutada:** Go race/build/vet/mod verify y formato;
`npm test` (2), `npm run build`, `npm run test:e2e` (21 Chromium) PASS.
La suite incluye ambos modos/aliases, crear/vincular/cancelar/esperado USD,
respuesta perdida en creación y pago con reload/retry, POST confirmado + GET
fallido, historial, móvil/desktop, rollback/concurrencia y upgrade desde 0007.
Resultados y límites en [STATUS](docs/STATUS.md).
**Excluidos:** liquidez 03.4, cobro/reparto MVP-04, recurrencia, dividir un gasto
entre planes, deshacer vínculos, correcciones, transferencias/conversiones y
backup/restore. Solo Chromium; no conformidad WCAG completa ni lector de
pantalla/Safari/Firefox verificados. 03.3 aceptado por el owner.

### Validación de MVP-03.2 (datos ficticios) — aceptada

Owner confirmó la verificación/aceptación el 2026-12-08. Se conservan los pasos
como recorrido reproducible y de regresión.

**Nuevo:** abrir ciclo con confirmación, consultar ciclos anteriores,
atribución inmutable de movimientos, límites de ciclo/semana/fin de semana,
calendario versionado, intervalos completos y total del ciclo sin doble conteo.
**Cambiado:** tras la primera apertura, los fondos de gasto cierran a Sobrante
al iniciar otro ciclo, no al cambiar el mes; ahorros permanecen. La primera
apertura preserva saldos/cierres legacy, no recupera reservas ya cerradas.
**También en scope de regresión:** setup, cuentas, ingresos/gastos,
categorías/archivo, presupuestos por mes calendario de 03.1, asignaciones,
metas, historial y retry. No se añaden conversiones ni reparto automático.

Desde la raíz, dos terminales:

```sh
cd web
npm ci
npm run build
```
```sh
cd server
go run ./cmd/wallet -db synthetic-cycles-03.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**.
Para hot reload, detener ese backend y usar desde `server/`
`go run ./cmd/wallet -db synthetic-cycles-03.db -dev`; desde `web/`,
`npm run dev`. Abrir **http://127.0.0.1:5173** o **http://localhost:5173**.
No usar bases reales ni dos backends sobre esta base.

En base sintética nueva, usar la fecha **hoy mostrada por la aplicación**:

1. Confirmar `Etc/UTC`, abrir Caja demo PEN con `1000` y fecha hoy.
2. En **Ciclos y controles de gasto → Iniciar un nuevo ciclo**, nombre
   Primer ciclo demo; pulsar **Iniciar ciclo** y revisar/confirmar. Una única
   apertura, sin cambio de saldo. No existe botón separado de cierre.
3. Abrir Comida fondo, propósito **Gastos del ciclo**, y Viajes demo,
   **Ahorro continuo**. Distribuir desde Sin asignar `300` a Comida y `100`
   a Viajes, fecha hoy. Patrimonio S/ 1.000, sin asignar S/ 600.
4. Crear categoría Comida demo en la sección de presupuestos mensuales.
   En Caja registrar gasto `80`, categoría Comida demo, desde Comida fondo,
   ciclo **Automático**, fecha hoy. Saldo físico S/ 920; fondo S/ 220,
   ahorro S/ 100, sin asignar S/ 600; ciclo consumido S/ 80.
5. En **Configurar calendario de controles**, guardar inicio lunes,
   fin de semana viernes–domingo. Elegir control **Semana**, referencia hoy:
   ver siete días completos. Guardar límite `50` para Comida demo: consumido
   S/ 80, restante **S/ −30**, aviso sin bloqueo presupuestario. Cambiar a
   **Ciclo completo**: consumo S/ 80; total del ciclo sigue S/ 80, no S/ 160.
   Fin de semana muestra S/ 80 si su intervalo incluye hoy; si no, S/ 0.
6. En Caja registrar ingreso `200`, fecha hoy. Saldo S/ 1.120 y sin asignar
   S/ 800; **Primer ciclo demo sigue activo**. Recibir ingreso no abre otro.
7. Iniciar/confirmar Segundo ciclo demo ese mismo día. Comida queda cero,
   Sobrante recibe S/ 220, Viajes conserva S/ 100. Patrimonio S/ 1.120 y
   sin asignar S/ 800 intactos. El ciclo nuevo tiene gasto cero.
8. Consultar Primer ciclo demo: gasto S/ 80. Su gasto físico conserva
   **Ciclo: Primer ciclo demo**, pese a abrir otro hoy. Registrar gasto nuevo
   `10` desde Sin asignar con ciclo Automático/categoría Comida demo:
   físico S/ 1.110, sin asignar S/ 790, ciclo nuevo consumido S/ 10;
   anterior sigue S/ 80. Mes calendario de 03.1 muestra S/ 90.
9. Seleccionar el control semanal guardado del primer ciclo. Cambiar el
   calendario a martes: ese control conserva su intervalo. Un nuevo intervalo
   solapado para la misma categoría/moneda/ciclo/tipo debe rechazarse sin
   escrituras; modificar el control guardado añade versión. USD permanece
   separado y sin gasto. Reiniciar backend con la misma base: ciclos, vínculos,
   cierres y límites persisten.

Diagnóstico: revisar fecha efectiva, ciclo atribuido, intervalo completo y
moneda. Para gastos retroactivos, escoger explícitamente un ciclo compatible;
no puede dejar descubierto un cierre de fondo ya ejecutado. Antes de la primera
apertura los movimientos históricos siguen sin ciclo, no se reasignan.
Ante envío incierto, conservar pestaña/URL y reintentar el mismo envío; ante
confirmado + lectura fallida, usar **Actualizar ciclos y controles**, solo GET.

Resultados automáticos actuales en [STATUS](docs/STATUS.md). Unit/integración
cubren fechas controladas marzo–abril y diciembre–enero; el navegador usa hoy y
verifica mismo día, cierre, controles y retry. Solo Chromium, sin garantía
WCAG completa ni restauración verificada. Borradores no enviados no se recuperan
al cerrar la pestaña. Excluidos: 03.3/03.4, conversiones, automatización de
apertura/reparto, correcciones y export/restore. 03.2 aceptado por el owner.

### Validación de MVP-03.1 (datos ficticios) — aceptación pendiente

Nuevo (no una corrección de una función previa): crear/renombrar/archivar
categorías de gasto, elegir categoría opcional al gastar, guardar límites
explícitos por mes/moneda y consultar consumo/restante e historial de límites.
El exceso avisa, no bloquea por presupuesto; sí siguen los controles de saldo.
Disponibles también para regresión: setup, aperturas, ingresos/gastos sin
categoría, billetera virtual, metas, asignación, cierres mensuales y retry.

Desde la raíz, construir y arrancar en dos terminales:

```sh
cd web
npm ci
npm run build
```
```sh
cd server
go run ./cmd/wallet -db synthetic-budget-03.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**.
Modo Vite alternativo: backend con
`go run ./cmd/wallet -db synthetic-budget-03.db -dev` desde `server/`,
`npm run dev` desde `web/`; abrir **http://127.0.0.1:5173** o
**http://localhost:5173**. No ejecutar dos backends sobre esa base a la vez.

En una base sintética nueva:

1. Confirmar `Etc/UTC`; abrir Caja demo PEN con `1000`, fecha `2026-01-01`.
2. En **Presupuestos mensuales → Gestionar categorías de gasto**, crear
   Comida demo. Elegir mes `2026-01`, moneda PEN. En **Configurar límite
   mensual**, seleccionar Comida demo y guardar `300`.
3. En la cuenta física registrar gasto `80` el `2026-01-02`, desde Sin asignar,
   categoría Comida demo. Esperado: saldo S/ 920, consumo S/ 80, restante S/ 220.
4. Registrar otro gasto `240` el `2026-01-03`. Esperado: saldo S/ 680,
   consumo S/ 320, restante **S/ −20** y aviso textual de exceso.
5. Cambiar a USD: consumo US$ 0, «Sin presupuesto». Volver a PEN y consultar
   `2026-02`: consumo S/ 0, «Sin presupuesto», no se repite el límite.
6. Volver a `2026-01`, guardar límite `350`: consumo S/ 320, restante S/ 30,
   saldo S/ 680 intacto. **Historial de límites del mes** muestra 300 y 350
   con timestamps de registro. Probar `0`: error con foco e importe conservado.
7. Renombrar Comida demo a Alimentos demo: mismo gasto y consumo, nombre actual
   en el historial. Archivar y confirmar: historial/límites permanecen, no se
   permite nuevo uso. No hay reactivación en este tramo.
8. Elegir **Sin categoría** y registrar gasto `10` el `2026-01-04`: saldo S/ 670,
   fila Sin categoría consumido S/ 10; Alimentos conserva S/ 320. Reiniciar
   el backend con la misma base: categorías, límites y eventos persisten.

Diagnóstico: contrastar mes de **fecha efectiva**, categoría y moneda, no
timestamp de registro ni saldo virtual. El presupuesto no reserva dinero.
Los intentos inciertos se recuperan en la misma pestaña/URL; tras confirmación
y lectura fallida, actualizar solo la consulta. No borrar storage ni la base.

Pruebas ejecutadas/resultados y límites de navegador: [STATUS](docs/STATUS.md).
Excluidos: periodos semanales/weekend, compromisos, ingresos esperados, liquidez,
correcciones, recategorización de historia y export/restore. Solo datos sintéticos;
aceptación manual pendiente, no reemplaza tu registro financiero.

### Validación de MVP-02 (datos ficticios)

Desde la raíz, en dos terminales:

```sh
cd web && npm ci && npm run build
```
```sh
cd server && go run ./cmd/wallet -db synthetic-wallet-02.db
```

Abrir `http://127.0.0.1:8787`. Para Vite usar los comandos y aliases de
«Arranque local». Usar una base sintética nueva para los importes siguientes:

1. Confirmar `Etc/UTC`. Abrir Caja demo en PEN con `100` y Banco demo en PEN
   con `200`, ambas el `2026-01-01`. En la billetera PEN: patrimonio y sin
   asignar S/ 300 cada uno.
2. Abrir la cuenta virtual Comida demo, tipo **Gastos del mes**. En **Distribuir
   dinero**, desde Sin asignar hacia Comida demo, `200` el `2026-01-02`.
3. Seleccionar Banco demo, registrar gasto `150` el `2026-01-03` con cargo a
   Comida demo. Banco queda en S/ 50; Caja conserva S/ 100. Visto después de
   enero: patrimonio S/ 150, sin asignar S/ 100, Comida cero y Sobrante S/ 50.
   Abrir el detalle de Comida para ver aporte, gasto y cierre del `2026-02-01`.
4. Crear Viajes demo de ahorro continuo en PEN. Distribuir `50` desde Sobrante
   a Viajes el `2026-02-01`: Sobrante cero, Viajes S/ 50, patrimonio intacto.
   Reintentar otro `0.01` desde Sobrante: rechazo sin cambios.
5. Crear Salud demo en USD con meta `100000` e hitos `20000`; sin aportes,
   faltan US$ 100.000 y el próximo hito es US$ 20.000. PEN permanece igual.
   El grupo es opcional y puede modificarse desde el detalle sin mover dinero.

El detalle físico contiene el gasto real; el detalle virtual presenta su uso
y el cierre por calendario. Para investigar un rechazo retroactivo, revisar
ambos saldos y el primer cierre mencionado. Solo Chromium automatizado;
aceptación manual y restauración de backups pendientes.

### Recorrido previo del Tracker

La apertura y sus correcciones de formulario ya fueron aceptadas por el owner.
Nuevo en este tramo: registrar movimientos sin categoría desde la cuenta
seleccionada, distinguir ingreso/gasto/apertura en el historial y validar
los cierres diarios. Siguen disponibles setup, listado, apertura PEN/USD
incluido cero, reintento idempotente y persistencia al reiniciar.

Desde la raíz, usar dos terminales:

```sh
# Terminal 1
cd web
npm ci
npm run build
```
```sh
# Terminal 2
cd server
go run ./cmd/wallet -db synthetic-movements.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**. Para Vite,
detener primero ese servidor, ejecutar desde `server/` el mismo comando con
`-dev` y desde `web/` ejecutar `npm run dev`; usar **http://localhost:5173**
o **http://127.0.0.1:5173**. Mantener la misma pestaña y URL para los reintentos.

1. En una base de prueba nueva confirmar `Etc/UTC`. Crear **Caja demo** en PEN
   con saldo `100.00` y fecha `2026-01-01`. Esperado: S/ 100.00 y una apertura.
2. En el detalle, seleccionar **Ingreso**, escribir `200.00`, fecha `2026-01-03`
   y registrar. Esperado: S/ 300.00, un ingreso y una apertura.
3. Seleccionar **Gasto**, importe `150.00`, fecha `2026-01-02`. Debe informar
   cuenta y cierre negativo del 2 de enero; el saldo sigue en S/ 300.00 y hay
   dos filas. Cambiar solo a `2026-01-03`: ahora quedan **S/ 150.00** y aparece
   un único gasto de **S/ -150.00**. Revisar importe, tipo y ambas fechas.
4. Probar cero, más de dos decimales y fecha anterior a apertura: errores y
   ninguna fila adicional. Reiniciar el servidor con la misma base y seleccionar
   Caja demo: deben persistir S/ 150.00 y tres eventos. Registrar observado y
   discrepancias antes de aceptar el tramo.

Ante respuesta incierta, seleccionar la misma cuenta después de recargar y usar
**Reintentar movimiento pendiente**. Ante confirmación seguida de fallo de
lectura, **Actualizar saldo e historial** solo reintenta GET. Ambos fallos se
ejercitan automáticamente; no hace falta provocar una desconexión manual.
Para investigar, comparar la fecha del cierre indicado (puede ser posterior a
la ingresada), el historial y la moneda. Comandos de pruebas arriba; resultados
del incremento en [STATUS](docs/STATUS.md).

## Recorrido manual de aperturas — aceptado

E2E del agente debe pasar antes de invitar a este paso; resultados actuales y
regresiones están en STATUS. Esta corrección no agrega operaciones financieras:
mejora inputs, selectores y feedback del formulario, manteniendo el acceso por
aliases loopback y el modo Vite.

| Función disponible que se probará | Resultado esperado |
|---|---|
| Setup inicial (solo en base nueva) | Input vacío; sugerencia de timezone que se aplica mediante botón explícito |
| Nombre e importe inicial | En formulario nuevo, vacíos con placeholders, también después de crear; vacío no equivale a cero. Un intento pendiente recupera sus datos |
| Selectores | Flecha separada del borde, espacio para texto, teclado nativo y fallback de alto contraste |
| Validación de formulario | Error junto al campo; foco al primer inválido o resumen enlazado si hay varios |
| Errores del servidor/conexión | En el formulario, no solo arriba de la página; valores conservados |
| Crear cuenta PEN/USD con apertura positiva o cero | Una cuenta, saldo exacto y un opening; ninguna apertura es income |
| Consultar listado, detalle e historial | Fecha efectiva y registro visibles, moneda separada |
| Rechazar importes/fechas/nombres inválidos | Error sin cuentas parciales |
| Retry de intento pendiente tras reload | Misma cuenta, no duplicación |
| Reiniciar backend con misma DB | Cuentas e historial conservados |
| Acceso compilado/Vite por localhost o IP | Creación sin forbidden_origin con el modo correcto |
| Creación confirmada con consulta posterior fallida | Mensaje de cuenta creada y botón de reintentar solo la consulta, nunca otro POST |

1. Si la base es nueva, comprobar timezone vacía. **Usar zona detectada** solo
   rellena el input; **Confirmar timezone** guarda. Una timezone inválida queda
   marcada junto al input sin borrar lo escrito.
2. Sin nombre/importe, pulsar Crear cuenta: resumen con enlaces y foco visible.
   Después escribir nombre e importe `1,2`: error debajo del importe, foco en él.
   Corregir a `2500.00`: desaparece el error sin perder el nombre.
3. Crear **Cuenta demo PEN** con `2500.00`, fecha no futura: ver **S/ 2,500.00**
   y un evento **Saldo inicial**, no income.
4. Comprobar nombre/importe vacíos tras éxito. Crear **Cuenta demo USD** con `0`:
   ver **US$ 0.00** y su única apertura. No se puede enviar importe vacío como cero.
5. Reutilizar un nombre: error debajo de Nombre; importe, moneda y fecha siguen
   presentes. No aparece un falso fallo de conexión ni se borra el formulario.
6. Seleccionar cuentas, inspeccionar fecha efectiva y timestamp de registro.
7. Reiniciar el servidor con la misma base; comprobar ambas cuentas/historial.
8. Revisar selectores con teclado, foco, móvil y mensajes. Registrar resultados/discrepancias
   antes de aceptar el recorrido; los tests del agente no sustituyen esta revisión.

Los fallos de conexión y de consulta posterior se simulan automáticamente en
`form-ux.spec.ts`; no necesitas interrumpir un envío real para comprobarlos.
Si hay un fallo real, el mensaje estará junto al envío. No usar un nuevo POST
para resolver una consulta fallida de una cuenta ya confirmada.

Un envío con resultado incierto conserva su key y payload en `sessionStorage`
de la pestaña, incluso tras reload. Reintentar usa el mismo contenido; una
respuesta de rechazo 400/409/422 permite editar. No borrar el almacenamiento ni
cerrar la pestaña para “resolver” un timeout: revisar/reintentar antes de crear
otro intento. No hay recuperación de borradores después de cerrar la pestaña.
Si quedó un intento pendiente por `forbidden_origin`, reiniciar el backend con
el modo correcto y usar **Reintentar mismo envío** desde la misma URL/pestaña.
No crear otro intento ni borrar la base para resolverlo.

## Navegación y aprendizaje

| Ruta / símbolos | Responsabilidad |
|---|---|
| `server/cmd/wallet/main.go` | Arranque real, flags, loopback, estáticos y shutdown |
| `server/internal/httpapi/api.go` · `New` | JSON estricto, endpoints, errores, Host/Origin y CSP |
| `server/internal/ledger/accounts.go` · `CreateAccount`, `ConfigureTimezone`, `Account`, `Events` | Dominio del recorrido y operación transaccional; DTOs monetarios string |
| `server/internal/ledger/movements.go`, `replay.go` · `RecordMovement`, `checkDailyCloses`, `recordOnce` | Movimientos con validación de cierres; deduplicación transaccional compartida con apertura |
| `server/internal/ledger/transfers.go` · `Transfer`, `web/src/TransferPanel.tsx` | Dos legs físicas atómicas, validación de ambas cuentas, resumen/confirmación y recuperación de intento incierto |
| `server/internal/ledger/{conversions,corrections,account_lifecycle,reporting}.go`, `server/internal/httpapi/tracker.go` | Cierre backend MVP-01: conversión/fees, correcciones, metadata/archivo, historial y reportes; sin UI nueva |
| `server/internal/ledger/{collections,income_rules,income_distribution}.go`, `server/internal/httpapi/income_distribution.go` | MVP-04 backend: cobros, reglas/versiones, preview de solo lectura y reparto atómico con snapshot |
| `server/internal/ledger/ledger.go` · `InTx`, consultas de saldo | Transacción inmediata y primitivas del ledger |
| `server/internal/sqlite/db.go`, `migrations/` | Opener, pragmas, migraciones 0001–0011 y constraints |
| `server/internal/ledger/budgets.go`, `web/src/BudgetPanel.tsx` | Categorías y versiones de límites por mes/moneda; consumo derivado exacto, sin reservas |
| `server/internal/ledger/{cycles,periods}.go`, `web/src/PlanningPanel.tsx` | Inicio manual, cierre atómico a Sobrante, atribución, calendario y controles coexistentes |
| `server/internal/ledger/plans.go`, `server/internal/httpapi/plans.go`, `web/src/PlansPanel.tsx` | Planes versionados, pagos y cancelación; backend añade cobros en collections.go, todavía sin controles de cobro en la UI |
| `server/internal/ledger/liquidity.go`, `server/internal/httpapi/liquidity.go`, `web/src/LiquidityPanel.tsx` | Snapshot conservador, cobertura única, horizonte inclusivo y buffer versionado; sin ejecutar saldos |
| `server/internal/ledger/wallet.go`, `web/src/VirtualWallet.tsx` | Propósitos por moneda; aportes, grupos, metas, cierre mensual y trazabilidad |
| `server/internal/money/` | Exactitud, formatos y límites; PercentFloor valida operandos no negativos/0..10000 bp; Neg/Rate no definen por sí solos políticas financieras |
| `web/src/main.tsx` | Composición de pantalla y consultas de cuentas/historial |
| `web/src/forms.tsx`, `api.ts` | Formularios, errores por campo/foco, pending key/retry y distinción POST confirmado vs GET fallido |
| `web/src/MovementForm.tsx` | Ingreso/gasto de la cuenta seleccionada, importe sin signo, feedback y reintento por cuenta |
| `web/src/money.mjs`, `style.css` | Importes exactos, controles nativos y responsive layout |
| `server/internal/` tests y `web/tests/` | Unit, integración real y navegador; trazabilidad en la spec |

Recorrido para onboarding: submit UI → handler POST → `CreateAccount` →
`InTx` → cuenta/evento/leg/deduplicación → commit → GET detalle/historial.
Antes de confirmar apertura, todos los registros se revierten si falla un paso.
Las respuestas de creación idempotentes son IDs originales, no saldos actuales.

## Fuentes

- [AGENTS](AGENTS.md): modalidad B por defecto y autorización por incremento.
- [MVP](docs/specs/mvp.md), [dominio](docs/specs/domain.md) y
  [Tracker](docs/specs/financial-tracker.md): alcance, reglas y verificación.
- [Arquitectura implementada](docs/ARCHITECTURE.md), [ADRs](docs/adr/):
  responsabilidades reales y decisiones.
- [Hoja de ruta MVP-03–05](docs/IMPLEMENTATION_ROADMAP.md):
  secuencia, dependencias y validación; bases de
  [presupuestos/liquidez](docs/specs/budget-liquidity.md),
  [distribución](docs/specs/income-distribution.md) y
  [conciliación/recuperación](docs/specs/reconciliation-recovery.md).
    03.1–03.4 y backend 04.1–04.3 implementados; frontend 04 pospuesto.
    MVP-05 sigue siendo documentación de desarrollo, no funcionalidad disponible.
- [Playbook](AI_ENGINEERING_PLAYBOOK_V0.1.md), [contexto sanitizado](docs/PRODUCT_CONTEXT.md)
  y [documento maestro](CONTEXTO_MASTERO.md): metodología/intención histórica;
  prevalecen las decisiones aprobadas posteriores.

## Skills de interfaz

Las skills locales en `.agents/skills/` se cargan bajo demanda; no cambian la
aplicación por sí solas. Su adopción no autoriza rediseños ni implementación.

| Skill | Uso | Fuente fijada |
|---|---|---|
| `@frontend-design` | Dirección visual, jerarquía, paleta y composición | [Anthropic, c82f95b](https://github.com/anthropics/skills/tree/c82f95bc9d46711013adb11f692bcd915f559ce0/skills/frontend-design) · Apache 2.0, licencia incluida |
| `@web-design-guidelines` | Revisar interfaz, formularios y accesibilidad | [Vercel, 5a37a63](https://github.com/vercel-labs/agent-skills/tree/5a37a6329fbad3666c3207392a6a7c0110e92efb/skills/web-design-guidelines) · upstream declara MIT en su README; no publica archivo LICENSE en esa revisión |
| `@ui-ux-pro-max` | Explorar opciones de UX, colores, responsive y React | [Next Level Builder, 10c9400](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill/tree/10c940056cce709c05df020b40e7113d62b3a30e/.claude/skills/ui-ux-pro-max) · MIT, licencia incluida |

UI/UX Pro Max requiere Python 3 para sus búsquedas locales; se incluyen datos,
scripts de ejecución y referencias, no su suite de tests ni el validador de datos
upstream. Sin `--persist` o `--preview` las búsquedas de ejemplo no escriben
documentos. No incluir datos privados en consultas. Sus resultados son propuestas,
no decisiones aprobadas; pueden sugerir landing pages, fuentes remotas o librerías
inadecuadas. No instalar dependencias, crear archivos de diseño ni usar recursos
externos sin autorización para el incremento correspondiente.

Las recomendaciones genéricas nunca sustituyen `AGENTS.md` ni las reglas de
dominio: no exponer borradores financieros en URLs ni convertir importes exactos a
`Number` para mostrarlos. Contraste, responsive y accesibilidad se verifican en
navegador; las skills no sustituyen E2E ni aceptación del owner.

No crear DOMAIN.md (dominio ya cubierto). Diferir CODEBASE_MAP hasta que README
no alcance; project-navigation hasta navegación recurrente; ledger-invariant-review
hasta una necesidad repetible de revisión; RUNBOOK hasta operación/recuperación
relevantes; agentes especializados hasta responsabilidades recurrentes justificadas.
No staging/commit/push sin autorización.
