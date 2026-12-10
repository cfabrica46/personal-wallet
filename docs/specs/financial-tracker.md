# MVP-01 — Financial Tracker

Estado: alcance documentado y políticas materiales aprobadas por el owner.
El owner completó y aceptó el recorrido de aperturas y sus correcciones UX.
Autorizó implementar ingresos/gastos y desarrollar los contratos restantes de
MVP-01. Los tramos posteriores están especificados para discusión e implementación
sucesiva; su verificación y aceptación siguen pendientes.

Modalidad B. Implementación prevista C3/U2/R3: UI/API/persistencia y dinero.
Objetivo de aprendizaje: recorrer un flujo completo y comprender sus garantías.
Fuente de reglas compartidas: [domain.md](domain.md), especialmente §4a–4b.

## Incremento backend aprobado e implementado — 2026-12-08

El owner autorizó toda la deuda MVP-01 solo en backend/API/SQLite y aprobó el
[contrato específico](tracker-backend.md), incluidas las decisiones de corrección,
saldo al corte y BL-04 backend. Este contrato sustituye las propuestas de backend
de los apartados posteriores; no implementa ni aprueba UI nueva.

Implementados conversiones/fees, reversas, ajustes de apertura, edición/archivo
de cuentas, categorías de ingreso, historial global y reportes por moneda.
`ledger/tracker_backend_test.go`, `httpapi/tracker_test.go` y
`sqlite/tracker_test.go` cubren FT-03–09/12 y las garantías FT-05/06/10/11 para
estos contratos. Evidencia actual en [STATUS](../STATUS.md), no en reportes históricos.
Frontend nuevo/recorrido integrado y aceptación manual pendientes.

## Resultado y alcance

Desde el navegador local, registrar dinero real y entender qué eventos explican
los saldos. No mostrar saldo como “available to spend” sin planificación.

- Cuentas PEN/USD: apertura cero/positiva fechada, metadatos editables, moneda
  inmutable y archivo restringido según dominio.
- Income, expense, transfers same-currency y conversions con ambos montos
  ejecutados y fee origen identificable. Aperturas/transfers/conversions no
  son ordinary income; fees se presentan separados.
- Reversas correctivas con motivo y fecha efectiva; ajuste vinculado para
  corregir una apertura. No editar/eliminar historia ni usar ajustes para
  simular un income/expense ordinario.
- Categorías configurables de income/expense, historial filtrable por cuenta,
  tipo, categoría y rango efectivo; dashboard por moneda y periodo.
- UI responsive con estados loading/empty/error/success, etiquetas accesibles,
  importes legibles y errores accionables. Persistencia tras reinicio de proceso.

Fuera: funds/allocations, budgets, commitments, expected income/distribution,
goals, reconciliación completa y refunds. Una devolución real no se registra
como ordinary income ni como reversa correctiva; su ejecución queda diferida.

## Flujos y contratos

1. Configurar timezone explícita; crear cuentas con fecha/saldo inicial.
2. Registrar income/expense el día efectivo, ver saldo e historial.
3. Transferir/converter mediante un formulario con origen, destino y confirmación;
   ningún estado parcial debe ser visible como resultado confirmado.
4. Corregir mediante reversa o ajuste de apertura con razón y vínculo;
   mostrar original, corrección, fechas efectivas y timestamps de registro.
5. Consultar reportes por fecha efectiva. Una corrección retroactiva puede
   recalcular periodos pasados; no ocultar la evidencia de esa corrección.
6. Reiniciar la aplicación conservando registros confirmados y deduplicación.

Backdating desde apertura, sin fecha futura y sin saldo negativo en cierres
diarios afectados. Con fecha sin hora no se inventa orden intradía. Los
rechazos son atómicos e identifican la cuenta/fecha afectada, sin inferir datos.

Idempotency debe cubrir al menos apertura, movimientos y correcciones:
misma key/contenido devuelve el resultado original; key reutilizada con contenido
distinto produce conflicto sin escritura. Confirmación y deduplicación persisten
juntas; un retry tras respuesta perdida/reinicio no duplica efectos.

## Prerequisites dentro del incremento, no una etapa backend independiente

- Definir y probar límites de dinero, overflow, parsing y formatting usados por
  estos flujos. No transportar/calcular amounts con pérdida de precisión en
  frontend. Contrato exacto de wire/input se documenta antes de implementación;
  no se considera decidido por los helpers actuales.
- Enforce de moneda de account/leg, historia auditable, checks dentro de la misma
  transacción e idempotency persistente. Evolución por migraciones, no reescritura
  silenciosa del esquema existente.
- Mantener bind local por defecto, validación autoritativa y controles contra
  requests web no autorizados. Sin registros financieros en logs.
- Diseñar export/recovery desde esta entrega; uso solo sintético hasta restauración
  comprobada. No presentar un build de paquetes como aplicación ejecutable.

## Primer recorrido autorizado — contrato técnico

Alcance: setup de timezone → creación atómica de cuenta/apertura → listado,
detalle e historial → retry y reinicio. No income/expense, edición/archivo,
transfers, conversions ni correcciones todavía.

- Go/SQLite: int64 minor units. JSON: minor units como string canónica decimal,
  sin signo ni ceros iniciales para apertura (excepto `"0"`), máximo MaxInt64.
  UI: dígitos con punto decimal opcional y hasta dos decimales, sin miles,
  comas, exponentes ni redondeo. Arithmetic frontend con BigInt, no Number.
- Monedas y enums existentes. Nombre trim, 1–100 caracteres; unicidad exacta
  conforme al esquema existente, sin política nueva case-insensitive.
- `effective_date`: fecha YYYY-MM-DD; `created_at`: UTC generado por servidor.
  Timezone IANA seleccionada explícitamente antes de apertura; hoy calculado en
  backend. No traducir la fecha efectiva a una supuesta hora UTC.
  Cambiar timezone después de crear cuentas queda fuera del recorrido.
- `GET /api/settings`, `PUT /api/settings` (`timezone`); respuestas incluyen
  timezone y fecha actual local (null si falta configurar).
- `POST /api/accounts` recibe `name`, `currency`, `kind`, `liquidity`,
  `opening: {amount_minor,effective_date}` y header `Idempotency-Key`.
  Respuesta 201: `{account_id,opening_event_id}`. Replay devuelve el mismo
  status/body, no una promesa de saldo actual.
- `GET /api/accounts`, `GET /api/accounts/{id}`,
  `GET /api/accounts/{id}/events`: listas JSON (vacías como `[]`), amounts como
  strings, fechas y moneda explícitas; saldo siempre derivado.
- Error `{error:{code,message,field?}}`: 400 estructura/header inválido,
  404 inexistente, 409 nombre/key en conflicto, 422 dominio, 503 DB ocupada,
  500 inesperado sin detalles internos. JSON estricto y tamaño acotado.
- Una transacción crea cuenta + opening + leg (incluso cero) + resultado
  idempotente persistido. Fallo revierte todo; misma key/payload normalizado
  devuelve IDs originales, otro contenido da conflicto. Retry se consulta
  antes de revalidar condiciones cambiantes. No keys nuevas por timeout.
- Migración nueva, nunca editar 0001: timezone, effective_date, deduplicación,
  unicidad de apertura, currency enforcement e historia financiera protegida.
- Bind loopback; same-origin/Host validation, sin CORS abierto ni logs de datos.
  La UI conserva el intento pendiente y su key para reintentar sin ambigüedad.

Salida verificable del recorrido: apertura PEN/USD/cero desde navegador,
fallo inducido sin residuos, retry simultáneo y tras reinicio, conflicto de key,
rechazo de fechas futuras y amounts inválidos, historial auditable y persistencia.
Cubre solo partes de FT-01/05/06/10; no marcar los FT completos como aceptados.

### UX del recorrido — corrección aprobada, 2026-12-07

Sin cambios de API, reglas financieras, esquema ni semántica de idempotency.

| ID | Comportamiento esperado | Evidencia automática |
|---|---|---|
| UX-01 | Formularios nuevos sin intento pendiente: nombre/importe/timezone vacíos con placeholders y labels; timezone detectada solo se aplica explícitamente. Nombre/importe vuelven a vacío tras éxito; apertura cero requiere escribir 0. Un intento pendiente recuperado conserva sus datos, no se trata como formulario nuevo | `form-ux.spec.ts`: text inputs / timezone required |
| UX-02 | Error específico debajo del campo con aria-invalid/describedby. Foco al único inválido; múltiples errores enfocan un resumen enlazado. Sin validación prematura en campo vacío no enviado | multiple errors |
| UX-03 | Error de servidor conserva valores; nombre duplicado permanece hasta cambiarlo. No se borra por salir del campo | duplicate name |
| UX-04 | Error de red/origen junto al envío, anunciado y enfocable incluso en móvil. Retry mantiene key/payload; no se habilita edición de un intento incierto | mobile network / E2E original lost-response |
| UX-05 | Select nativo con espacio reservado para flecha decorativa; teclado y alto contraste conservados | native selects |
| UX-06 | Cuenta confirmada + fallo de lectura muestra éxito y aviso distinto. Reintentar consulta ejecuta GET, nunca repite POST | confirmed creation |

Setup y creación son formularios con feedback independiente. Fecha actual y
selecciones iniciales se mantienen; esta corrección afecta valores textuales,
no esas políticas. Una validación rechazada no limpia los datos escritos; una
cuenta confirmada sí limpia nombre/importe. Aceptación manual sigue pendiente.

## Verificación del primer recorrido — 2026-12-03

Implementado y automáticamente verificado; aceptación manual pendiente:

| Parte / criterios FT parciales | Evidencia ejecutable |
|---|---|
| Apertura/saldo/historial; FT-01 | `ledger.TestCreateOpeningAndReplayAcrossReopen`, `TestValidationAndZero`; E2E `web/tests/e2e/opening.spec.ts` |
| Rollback, retry concurrente/persistido; FT-05/10 | `TestCreateRollbackAndConstraints`, `TestConcurrentReplayAcrossHandles`; E2E pierde respuesta tras commit y reinicia el proceso real |
| Input, fecha, moneda, límites; FT-06 | `money/boundaries_test.go`, `httpapi.TestAccountHTTPFlowAndSecurity`, `web/tests/money.test.mjs` |
| Historia y evolución de esquema | `TestCreateRollbackAndConstraints`, `sqlite.TestUpgradeFromVersionOnePreservesSyntheticHistory`; tests previos de migración/locking conservados |

El primer E2E descubrió un conflicto de patrones ServeMux al incluir estáticos;
se corrigió y el test HTTP ahora monta estáticos también. Un segundo fallo expuso
nombres de controles no inequívocos; se ajustaron etiquetas accesibles y se
revalidó el recorrido real. No se alteraron resultados financieros esperados.

Regresión de integración 2026-12-06: el E2E original no cubría Vite ni localhost.
`web/tests/e2e/origins.spec.ts` añade creación real sin interceptar requests en
cuatro combinaciones: UI compilada/Vite × IP/localhost. La matriz verifica 201,
saldo e historial. `cmd/wallet/origins_test.go` y `httpapi.TestAccountOriginBoundary`
mantienen allowlists exactas, dev opt-in y rechazo sin escrituras de
Host/Origin externos/null, puerto/esquema incorrectos, metadata cross-site
y X-Forwarded-Host falsificado. El workflow exige esta evidencia y una lista
funcional/esperados antes de solicitar validación manual.

## Aceptación del Tracker completo — todavía pendiente

### Segundo recorrido: ingresos y gastos

Desde el detalle de una cuenta activa: elegir ingreso o gasto, introducir una
magnitud estrictamente positiva en la moneda indicada y una fecha efectiva.
Desde MVP-03.1 hay categoría opcional en gastos nuevos, con catálogo compartido,
renombrado y archivo; no recategorización de eventos previos ni categorización
de ingresos en este tramo. Contrato en [presupuestos](budget-liquidity.md).
Los filtros/dashboard completos de FT-09 siguen pendientes.
Desde MVP-02 el gasto usa el saldo sin asignar por moneda
o `fund_id` opcional de una cuenta virtual de esa moneda. Historial: tipo real, importe con signo, moneda, fecha y hora de
registro separadas. La apertura sigue siendo un evento distinto.

`POST /api/accounts/{id}/events` con `Idempotency-Key` y JSON
`{kind, currency, amount_minor, effective_date}`. `kind` = `income|expense`;
se aplican el formato exacto y calendario de apertura, salvo que cero no es
válido. Devuelve 201 `{event_id}` también en replay. La key identifica cuenta,
operación y contenido; compartir una key entre aperturas y movimientos es
conflicto (409). No devolver el saldo histórico como si fuese el saldo actual.
404 cuenta inexistente; 422 moneda, importe, cuenta archivada, fecha o cierre
inválido. Un cierre negativo o fuera de int64 identifica cuenta y primer día
afectado. Comprobar en transacción también cierres posteriores a la fecha
ingresada. No ordenar saldos intradía. Rechazo/fallo no consume la key.

Post confirmado + lectura fallida: reintentar solo lectura. Resultado incierto:
conservar cuenta/key/contenido tras reload en la misma pestaña. Salida FT-01,
05, 06, 10, 11 para estas operaciones: ejemplos de la tabla, dos gastos
concurrentes que no caben juntos, overflow posterior y reintento sin duplicación.

### Contratos de los siguientes tramos (desarrollo pendiente)

#### Transferencias · contrato aprobado, 2026-12-08

Owner aprobó este incremento vertical de deuda MVP-01, modalidad B,
C3/U2/R3. No autoriza conversiones, correcciones ni el resto del Tracker.
Objetivo de aprendizaje: traslado físico vs reasignación virtual.

- `POST /api/transfers` con `source_account_id`, `destination_account_id`,
  `currency`, `amount_minor`, `effective_date` y `Idempotency-Key`.
  Importe positivo int64 canónico en minor units string. Respuesta 201
  `{event_id}`, idéntica en replay; otro payload con la misma key da 409.
- Dos cuentas activas distintas de igual moneda PEN/USD; fecha desde la apertura
  de ambas hasta hoy en timezone financiera. Verificar todos los cierres diarios
  afectados de ambas cuentas, incluidos overflow y saldo insuficiente posterior.
- Un evento `transfer`, legs `source` negativa y `destination` positiva,
  deduplicación y atribución automática de ciclo vigente bajo una transacción.
  No crea ingreso/gasto, categoría, fee, aporte ni cierre de ciclo.
  Patrimonio por moneda, fondos y Sin asignar permanecen intactos; no requiere
  dinero Sin asignar. Pasar de líquido a reservado sí reduce liquidez elegible.
- UI: origen/destino/importe/fecha → resumen «sale de / entra en» → confirmación.
  Historia de ambas cuentas expone mismo evento, importe firmado y contraparte.
  Intento incierto conserva key/body en la misma pestaña tras reload; rechazo
  permite editar sin perder campos. Éxito con GET fallido reintenta solo lectura.
- Errores: 400 JSON/key; 404 cuenta ausente; 422 cuentas iguales, archivadas,
  moneda, fecha, importe o cierre inválidos; 409 conflicto de key; 503 DB ocupada.
- Salida FT-02/03/05/06/10/11: A=1000/B=500 → transferir 300 → 700/800;
  asignación total intacta, dos monedas, fallo entre legs y al guardar replay,
  concurrencia por saldo/key, reapertura/retry y seguridad HTTP negativa.
  E2E real compilado/Vite × IP/localhost, confirmación, errores/foco, móvil,
  respuesta perdida/reload/retry y POST confirmado + fallo de lectura.
  Aceptación manual del owner se registra aparte.

**Evidencia ejecutada:** `ledger/transfers_test.go` cubre FT-02/03 y garantías
FT-05/06/10/11 para esta operación, patrimonio totalmente asignado, límite int64,
ambas aperturas, Lima/UTC, cierres posteriores, rollback entre legs/resultados,
competencia por saldo/key, reopen/replay y atribución de ciclo sin consumo.
`httpapi/transfers_test.go` cubre contrato y seguridad negativa. Browser:
`transfers.spec.ts` (4 casos) y `transfers-flow.ts`/`origins.spec.ts` (compilado/
Vite × IP/localhost, reinicio real y replay). Suite final 28/28 Chromium PASS;
Go race/build/vet/mod verify y web test/build PASS. Esto no verifica conversiones,
correcciones, restore ni cierre de todo FT-01–12; aceptación owner pendiente.

Las tablas/propuestas históricas de transferencias siguientes quedan concretadas
por el contrato anterior. Los demás tramos continúan pendientes.

| Tramo / flujo en navegador | Datos y efecto confirmado | Rechazos / evidencia de salida |
|---|---|---|
| Transferencia: seleccionar origen, destino y confirmar resumen | Cuentas físicas activas distintas, moneda común, importe positivo, fecha y key. Un evento con débito y crédito iguales. Propósitos intactos. | Rechazar misma cuenta, monedas distintas, saldo físico insuficiente o cierre inválido. FT-02/03/05/11: fixture A/B, fallo entre legs, retry después de reinicio; total por moneda intacto. |
| Conversión: revisar ambos importes y comisión antes de confirmar | Dos cuentas activas en monedas distintas, importes origen y destino ejecutados positivos, comisión origen ≥0, fecha y key. Derivar tasas de los importes exactos (half-even, 4 decimales). Presentar comisión separada. | Rechazar misma moneda, sobregiro al incluir la comisión y overflow en cualquier cierre; rollback de todas las legs. FT-03/04/06: ejemplo USD→PEN y caso sin comisión. |
| Corrección desde un evento: revisar original, motivo y fecha | Reversa enlazada de evento elegible, con legs opuestas incluidas fees; para apertura, ajuste firmado vinculado. Mostrar original, corrección y timestamps; confirmar con key. | Motivo vacío, segunda reversa, reversa de reversa o cierre inválido: ningún efecto. FT-07/09/12; AC14/15: corregir en mismo periodo y en otro mantiene ambas fechas. Refund real fuera. |
| Editar o archivar desde detalle | Editar nombre/tipo/liquidez; conservar moneda, IDs e historia. Confirmar archivo solo con saldo cero y sin referencias pendientes. Consultar cuentas archivadas e incluirlas en reportes históricos. | Nombre en conflicto, intento de cambiar moneda o movimiento nuevo sobre archivada: rechazo. FT-08: edición no altera legs; archivo y alta de movimiento concurrentes deben respetar precondiciones. |
| Categorías, historial y dashboard | Configurar categorías de ingreso/gasto y elegir una compatible en movimientos nuevos. Los anteriores sin categoría siguen consultables. Filtrar cuenta/tipo/categoría/rango efectivo inclusivo. Mostrar saldo por moneda e ingresos, gastos, fees y efectos correctivos del periodo por separado. | Rechazar categoría incompatible y rango invertido. FT-09, AC14/15 y M1–M5: filtros combinados, periodo vacío, cuentas archivadas y reversa en periodo distinto. No sumar PEN con USD ni contar aperturas/transferencias como ingreso. |

Antes de cada implementación acordar el contrato REST de ese tramo y cualquier
decisión material pendiente (p. ej., ciclo de vida de categorías ya usadas).
Los siguientes contratos de interfaz son **propuestas**, no rutas disponibles.
Para operaciones financieras se conserva el formato de minor units, errores
por campo y el protocolo confirmación/replay de este segundo recorrido.

**Transferencias · FT-02/03/05.** Propuesta: `POST /api/transfers` recibe
`source_account_id, destination_account_id, currency, amount_minor, effective_date`
y key. La confirmación muestra «sale de / entra en» con importes y moneda; tras
201 `{event_id}`, ambos historiales referencian ese mismo evento, con importe
firmado desde la perspectiva de cada cuenta. Releer ambos saldos tras commit.
Verificar en SQLite el fallo después de la primera leg y, desde navegador, el
reintento con A=1,000 y B=500 PEN: mover 300 una sola vez deja 700 y 800.

**Conversiones · FT-03/04/06.** Propuesta: `POST /api/conversions` recibe el par
de cuentas, sus monedas, `source_amount_minor`, `destination_amount_minor`,
`source_fee_minor` explícito (admite `"0"`), `effective_date` y key; devuelve un
`event_id`. Mostrar principal, comisión y débito total antes de confirmar. En
detalle, agrupar las legs por evento y mostrar sus roles: el historial anterior
de una fila por leg sin rol no basta. Probar fee que agota el saldo frente a fee
que lo excede por una unidad, fallo entre legs, y tasas/fee de FT-04. No inferir
el monto ejecutado a partir de una tasa introducida ni valorar el patrimonio en
una supuesta moneda común.

**Correcciones · FT-07/09/12.** Propuesta: desde el evento original invocar
`POST /api/events/{id}/reversals` con `reason, effective_date`, o
`POST /api/events/{opening_id}/adjustments` con `reason, effective_date,
currency, delta_minor` firmado. Ambas mutaciones llevan key y devuelven el ID
del evento nuevo. El detalle enlaza en ambos sentidos e identifica qué periodo
cambió. Comprobar dos reversas concurrentes: una sola reversa confirmada,
replay de su propia key permitido. Para ajuste de apertura probar +20 sobre
100 y un débito que excede el saldo. Acordar antes de implementar la elegibilidad
de motivos/fechas límite no resueltos (por ejemplo, reversa anterior al original);
no tratar esos casos como permisos implícitos.

**Ciclo de cuenta · FT-08.** Propuesta: `PATCH /api/accounts/{id}` para
metadatos y `POST /api/accounts/{id}/archive` para archivo. Separar ambas
acciones: el nombre nuevo se muestra en la cuenta existente sin clonar eventos.
Mostrar la razón si no se puede archivar; comprobar saldo y referencias bajo el
mismo bloqueo de escritura. El estado archivado persiste al reiniciar y no
aparece como destino válido de movimientos. Una consulta histórica conserva
la cuenta y sus operaciones. Probar también intento directo por API, no solo
opciones deshabilitadas en UI.

**Categorías, filtros y reportes · FT-09.** Propuesta: `GET/POST /api/categories`
para listar/crear por nombre y tipo. Extender alta de movimientos con
`category_id` opcional, preservando el replay de movimientos anteriores sin ese
campo. Proponer `GET /api/events` con filtros combinables `account_id, kind,
category_id, from, to` y `GET /api/reports` por periodo. Distinguir saldo
registrado por moneda de flujos del periodo; mostrar ceros y lista vacía
cuando no haya actividad. Un gasto en M1 con reversa en M2 conserva el gasto
en M1 y presenta su efecto correctivo en M2, también al filtrar por la
categoría del original. Probar dos monedas y operaciones con varias legs:
ningún filtro debe contar dos veces un evento ni clasificar una fee como
gasto ordinario. Acordar edición/archivo de categorías y presentación del
saldo a fecha de corte antes de fijar el contrato final.

Para cerrar MVP-01: evidencia FT-01–12, recorrido integrado M1–M5 y aceptación
owner. Recovery transversal: el export deberá preservar cuentas, moneda,
settings, eventos/legs, fechas, categorías, vínculos y resultados idempotentes;
restaurar en base vacía y contrastar saldos, historia y replay antes de depender
de datos reales. No se implementa export en el tramo de ingresos/gastos.

**Evidencia del segundo recorrido:** `ledger/movements_test.go` cubre FT-05/06/11
con cierres, concurrencia, rollback y replay; `sqlite/db_test.go` comprueba
replay de una apertura escrita antes de 0003. `origins.spec.ts` ejerce FT-01/11
con movimientos en los cuatro modos/aliases; `opening.spec.ts` añade respuesta
perdida y reinicio del proceso para FT-05/10. `form-ux.spec.ts` comprueba que
reintentar lectura de un gasto confirmado no repite el POST. Owner: apertura
aceptada; ingresos/gastos pendientes de validación manual.

U = unit/domain, I = integración con SQLite/API real, E = navegador/E2E.
La tabla siguiente conserva el contrato completo previsto.

| ID / dominio | Escenario sintético y resultado esperado | Automática prevista / manual |
|---|---|---|
| FT-01 · I1/I3 · AC1–2/11 | Apertura 2,500 PEN; expense 180.50 → 2,319.50. Otra cuenta abre en cero con un único opening; ninguna apertura es income | U/I/E; manual M1 |
| FT-02 · I4 | A=1,000 PEN, B=500; transfer 300 → A=700, B=800, total=1,500; ningún income/expense ordinario | I/E; M2 |
| FT-03 · I4 · AC3 | Fallo entre legs → ninguna escritura parcial; retry confirmado crea una sola operación | I con fallo inducido; M5 para error/retry visible |
| FT-04 · I1/I5 · AC4 | USD=1,000, PEN=0; convertir 200 USD→740 PEN, fee 2 USD → USD=798, PEN=740; tasas 3.7000/3.6634, fee separado, ordinary income=0 | U/I/E; M2 |
| FT-05 · I4 · AC8 | Retry idéntico, simultáneo o tras reinicio → mismo evento; key con payload distinto → conflicto sin cambios | I/API; M5 |
| FT-06 · I1/I2 | Currency mismatch, exceso de precisión, importe inválido/overflow o overdraft → error sin cambios parciales | U/I; M3 |
| FT-07 · I7 | Expense 180.50 sobre 2,500; reversa correctiva restaura 2,500, mantiene original/vínculo/motivo; segunda reversa rechazada | U/I/E; M4 |
| FT-08 · I7 · AC12 | Editar nombre conserva importes/fechas; cambio de moneda rechazado; archivo solo a cero sin referencias pendientes, conserva historial y bloquea nuevos movimientos | I/E; M4 |
| FT-09 · I1/I3/I7 | Reportes filtran por fecha efectiva/categoría/cuenta, separan monedas y fees; AC14–15 aplican efectos correctivos en su periodo, sin borrar originales | U/I/E; M4 |
| FT-10 · I4 | Stop/start del proceso mantiene saldos, eventos e idempotency. Doble envío/errores de formulario no duplican eventos | I/E; M5 |
| FT-11 · I2 · AC13 | D1 apertura 100 PEN, D3 ingreso 200; expense 150 en D2 rechazado por cierre −50. Antes de apertura y futuro también rechazados; 150 en D3 deja cierre 150 y es válido | U/I/E; M3 |
| FT-12 · I7 | Apertura errónea 100 PEN; ajuste +20 con motivo deja 120, conserva opening=100 y vínculo. Ajuste que vulnera política de saldo se rechaza | U/I/E; M4 |

## Validación del owner y cierre

Preparar una base sintética aislada y comandos de arranque reales cuando existan.
Cada escenario registra esperado, observado y discrepancias; nunca marcarlo
realizado por ejecutar el agente los tests.

- **M1:** crear cuentas PEN/USD (incluida cero), registrar income/expense;
  contrastar dashboard e historial con FT-01.
- **M2:** ejecutar transfer y AC4 en fixtures separados; revisar patrimonio por
  moneda, fee y ausencia de income ficticio.
- **M3:** probar inputs inválidos, overdraft y backdating de FT-11; comprobar
  error claro y ausencia de cambios.
- **M4:** corregir apertura y expense, comparar periodos, revisar audit trail,
  editar nombre y probar restricciones de archivo. Explorar teclado/layout móvil.
- **M5:** repetir envío, simular respuesta perdida mediante herramientas del
  incremento y reiniciar proceso; comprobar que no se duplican efectos.

El agente entrega comandos/results de backend/frontend/build/E2E realmente
ejecutados, tests asociados a FT, limitaciones, recorrido UI→API→transacción,
errores/correcciones relevantes y DIA. El owner valida la aplicación y acepta
el incremento; staging/commit siguen requiriendo autorización separada.
