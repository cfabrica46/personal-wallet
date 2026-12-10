# MVP-01 — Financial Tracker

Reglas compartidas: [dominio](../DOMAIN.md). Para conversiones, correcciones, ciclo de cuenta, categorías y reportes, consultar el [contrato backend](tracker-backend.md).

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

## Garantías transversales

- Enforce de moneda de account/leg, historia auditable, checks dentro de la misma
  transacción e idempotency persistente. Evolución por migraciones, no reescritura
  silenciosa del esquema existente.
- Mantener bind local por defecto, validación autoritativa y controles contra
  requests web no autorizados. Sin registros financieros en logs.
- Diseñar export/recovery desde esta entrega; uso solo sintético hasta restauración
  comprobada. No presentar un build de paquetes como aplicación ejecutable.

## Apertura de cuentas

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
cuenta confirmada sí limpia nombre/importe.

### Segundo recorrido: ingresos y gastos

Desde el detalle de una cuenta activa: elegir ingreso o gasto, introducir una
magnitud estrictamente positiva en la moneda indicada y una fecha efectiva.
Desde MVP-03.1 hay categoría opcional en gastos nuevos, con catálogo compartido,
renombrado y archivo; no recategorización de eventos previos ni categorización
de ingresos en este tramo. Contrato en [presupuestos](budget-liquidity.md).
El contrato de filtros y reportes de FT-09 está en [Tracker backend](tracker-backend.md).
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

### Transferencias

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

### Recorrido integrado

| Tramo / flujo en navegador | Datos y efecto confirmado | Rechazos / evidencia de salida |
|---|---|---|
| Transferencia: seleccionar origen, destino y confirmar resumen | Cuentas físicas activas distintas, moneda común, importe positivo, fecha y key. Un evento con débito y crédito iguales. Propósitos intactos. | Rechazar misma cuenta, monedas distintas, saldo físico insuficiente o cierre inválido. FT-02/03/05/11: fixture A/B, fallo entre legs, retry después de reinicio; total por moneda intacto. |
| Conversión: revisar ambos importes y comisión antes de confirmar | Dos cuentas activas en monedas distintas, importes origen y destino ejecutados positivos, comisión origen ≥0, fecha y key. Derivar tasas de los importes exactos (half-even, 4 decimales). Presentar comisión separada. | Rechazar misma moneda, sobregiro al incluir la comisión y overflow en cualquier cierre; rollback de todas las legs. FT-03/04/06: ejemplo USD→PEN y caso sin comisión. |
| Corrección desde un evento: revisar original, motivo y fecha | Reversa enlazada de evento elegible, con legs opuestas incluidas fees; para apertura, ajuste firmado vinculado. Mostrar original, corrección y timestamps; confirmar con key. | Motivo vacío, segunda reversa, reversa de reversa o cierre inválido: ningún efecto. FT-07/09/12; AC14/15: corregir en mismo periodo y en otro mantiene ambas fechas. Refund real fuera. |
| Editar o archivar desde detalle | Editar nombre/tipo/liquidez; conservar moneda, IDs e historia. Confirmar archivo solo con saldo cero y sin referencias pendientes. Consultar cuentas archivadas e incluirlas en reportes históricos. | Nombre en conflicto, intento de cambiar moneda o movimiento nuevo sobre archivada: rechazo. FT-08: edición no altera legs; archivo y alta de movimiento concurrentes deben respetar precondiciones. |
| Categorías, historial y dashboard | Configurar categorías de ingreso/gasto y elegir una compatible en movimientos nuevos. Los anteriores sin categoría siguen consultables. Filtrar cuenta/tipo/categoría/rango efectivo inclusivo. Mostrar saldo por moneda e ingresos, gastos, fees y efectos correctivos del periodo por separado. | Rechazar categoría incompatible y rango invertido. FT-09, AC14/15 y M1–M5: filtros combinados, periodo vacío, cuentas archivadas y reversa en periodo distinto. No sumar PEN con USD ni contar aperturas/transferencias como ingreso. |

Para cerrar MVP-01: evidencia FT-01–12, recorrido integrado M1–M5 y aceptación
owner. Recovery transversal: el export deberá preservar cuentas, moneda,
settings, eventos/legs, fechas, categorías, vínculos y resultados idempotentes;
restaurar en base vacía y contrastar saldos, historia y replay antes de depender
de datos reales. No se implementa export en el tramo de ingresos/gastos.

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

Preparar una base sintética aislada.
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

## Validación manual: ingresos y gastos

Usar el [arranque local](../../README.md#arranque-local) con una base sintética nueva.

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

## Validación manual: transferencias

Usar el [arranque local](../../README.md#arranque-local) con una base sintética nueva.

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
