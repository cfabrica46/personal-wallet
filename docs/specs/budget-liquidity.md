# MVP-03 · Presupuestos y liquidez

Reglas compartidas: [dominio](../DOMAIN.md). Integración de BL-04: [Tracker backend](tracker-backend.md).

## Objetivo y límites

Responder cuánto se ha gastado contra un límite y qué capacidad de gasto
existe por moneda, distinguiendo dinero registrado, reservas y planes.
Un presupuesto no es un fondo; un compromiso y un ingreso esperado no alteran
saldos (I1–I3, I6). Sin pagos, bancos, cambio de moneda ni proyección multimoneda.
No completar implícitamente todo el backlog de MVP-01.

## Entregas y flujos

1. **03.1 · Categorías y mes:** configurar categoría, elegirla al registrar
   gasto y consultar límite, consumido y restante del mes/moneda.
   Reutilizar FT-09; los movimientos anteriores sin categoría siguen visibles.
2. **03.2 · Periodos:** configurar inicio de semana y límites de fin de semana;
   consultar consumo sin duplicar el gasto en agregados. Usar fechas efectivas
   y timezone de reporte, no timestamp de registro.
3. **03.3 · Planes:** crear/consultar/cancelar compromisos e ingresos esperados.
   Pagar un compromiso registra o vincula un único gasto compatible y actualiza
   el pendiente atómicamente. No crear un segundo gasto al vincular uno existente.
   El ingreso esperado es el mismo objeto que cobrará MVP-04.
4. **03.4 · Liquidez:** mostrar horizonte, liquidez elegible, restricciones,
   cobertura de obligaciones, buffer y disponible o déficit por moneda.
   Cada reserva puede cubrirse una sola vez; no atribuir sin asignar a un banco.

## Criterios de aceptación

U = dominio; I = SQLite/API; E = navegador real; M = owner con datos sintéticos.

| ID / invariantes | Escenario y resultado exigido | Verificación prevista |
|---|---|---|
| BL-01 · I1/I3 | Límite 300 PEN, gasto categorizado 80: consumido 80, restante 220. Aperturas, ingresos, aportes y transferencias no son consumo. USD separado. | U/I/E/M: 03.1 |
| BL-02 · I7 | Gasto anterior sin categoría permanece visible. Categoría incompatible se rechaza sin evento. No modificar silenciosamente un gasto ejecutado para categorizarlo. | I/E/M: 03.1 |
| BL-03 · I1/I7 | Gasto único de 20 incluido en controles mensual/semanal, con sublímites coexistentes: cada control muestra 20; total agregado sigue 20. Fronteras de mes/año y timezone explícitas. | U/I/E/M: 03.2 |
| BL-04 · I7 | AC14–15: corrección efectiva en el mes original cambia ese mes; en otro mes mantiene consumo original y muestra efecto correctivo en el nuevo. Mes/semana/weekend aplican la fecha de cada efecto; ciclo compatible de la reversa, original inmutable. | U/I/E/M: correcciones del Tracker. |
| BL-05 · I3/I4 | Crear/cancelar plan no cambia patrimonio ni saldo virtual. Pagar compromiso de 80 genera/vincula un solo gasto de 80; retry devuelve resultado original. | I/E/M: 03.3 |
| BL-06 · I2/I3 | Compromisos 80 y 70 comparten fondo elegible de 100: máximo 100 cubiertos, 50 sin cubrir. La reserva no puede reutilizarse para cada obligación. | U/I/E/M: 03.4 |
| BL-07 · I1/I3 | Mostrar disponible negativo como déficit, nunca truncarlo a cero. Sin próximo ingreso, vencidos y vencimiento en día de cobro siguen la política aprobada. | U/I/E/M: 03.4 |
| BL-08 · I4/I9 | Cero/importe inválido, moneda incompatible, referencia inválida, conflicto de key o fallo intermedio: error explícito sin ejecución parcial. Concurrencia y restart/retry no duplican gasto. | U/I/E |

## Contratos técnicos por incremento

### 03.4 · Contrato aprobado, 2026-12-08

- Snapshot actual en una transacción, fecha de hoy según timezone configurada,
  timestamp UTC de cálculo; PEN/USD independientes. No proyección de movimientos,
  apertura de ciclos, reasignaciones ni escrituras al consultar.
- `L` suma exacta de saldos físicos `liquid`; `N` muestra por separado `reserved`.
  `R` suma todos los fondos virtuales (gasto, ahorro y Sobrante). No se atribuyen
  fondos ni Sin asignar a bancos. Se protege R entero aun si parte del dinero
  físico está en N: política deliberadamente conservadora, puede subestimar.
- Horizonte: primera fecha de esperado abierto con remanente positivo y
  fecha >= hoy, misma moneda. Incluye obligaciones vencidas y las que vencen
  exactamente ese día. Sin esperado futuro/hoy, todos los compromisos abiertos.
  Esperados atrasados se listan como advertencia y no fijan horizonte. El importe
  esperado nunca incrementa L. Cerrados/cancelados no participan.
- `C` suma remanentes de compromisos incluidos. Por fecha de vencimiento y luego
  orden de creación persistido (rowid, no ID aleatorio), cada compromiso con
  fondo recibe `min(remanente, saldo de fondo aún no usado)`. `K` suma cobertura.
  Sin fondo explícito: cobertura cero. No usa categoría para inferir fondos.
  Se muestran excluidos del horizonte, remanente, cubierto y descubierto.
  La cobertura es de propósito, no garantía de liquidez física ni autorización
  para gastar: incluso K positivo puede coexistir con déficit si R > L.
- **Disponible = L − R − (C − K) − B**; nunca truncar a cero. Buffer B por moneda,
  int64 no negativo, cero inicial explícito; solo parámetro, no reserva real.
  Historial append-only, versión observada, idempotencia durable. Una edición
  concurrente obsoleta rechaza 409 `stale_buffer`; replay confirmado precede.
- REST: `GET /api/liquidity?currency=PEN|USD` devuelve desglose, cuentas/fondos,
  compromisos, esperados, horizonte nullable, buffer y versiones. Importes strings;
  agregados `big.Int`. `POST /api/liquidity/buffer`
  `{currency,amount_minor,version_id}` → `{id}`, con Idempotency-Key. Versión vacía
  solo antes de configurar esa moneda. 400 JSON/key; 422 moneda/importe;
  409 versión/key; 503 ocupado. Migración nueva 0009; tabla legacy
  `liquidity_buffers` conservada sin reinterpretar datos. Sin dependencias nuevas.
- Criterios BL-06/07/08: 1000 líquidos, fondos 300, obligaciones 250/cobertura
  100/buffer 50 → 500; fondo 100 compartido por 80/70 → 80/20, descubierto 50.
  Mixto: L=200,N=800,R=300,C=150,K=100,B=50 → −200. Sin próxima fecha,
  mismo día, vencidos, esperados atrasados, PEN/USD, cancelación/parciales,
  empate estable, ciclos/cierre a Sobrante y totales >int64. Buffer: fallo
  intermedio, carrera, reapertura/retry, conflicto y upgrade conservando historia.
  Browser: modos/aliases README, buffer perdido/reload/retry, éxito + GET fallido,
  errores/foco, móvil/desktop. Owner valida después del E2E.

Fuera: cobro/reparto MVP-04, controles de ejecución basados en disponible,
prioridades configurables, simulación histórica/futura, correcciones y restore.

### 03.3 · Contrato aprobado, 2026-12-08

Owner aprobó parciales, un gasto completo para un solo compromiso (sin dividir),
rechazo de sobrepago, cambios auditables y cancelación solo del remanente.

- Planes de tipo `commitment` o `expected_income`, moneda PEN/USD inmutable,
  descripción, importe positivo int64 y fecha prevista date-only (pasada o futura).
  Compromiso admite categoría/fondo opcionales; esperado admite cuenta prevista
  opcional de igual moneda. Referencias son instrucciones explícitas: si se
  indican en un compromiso, el gasto debe coincidir; omitirlas no restringe
  categoría/fondo. El vencimiento no restringe la fecha real del pago.
- Estados: pendiente, parcial, completado y cancelado. Ejecutado es suma exacta
  de vínculos; pendiente = importe − ejecutado mientras siga abierto. Al cancelar,
  pendiente cero y cancelado = importe − ejecutado. No se borran hechos.
- Edición abierta añade versión de descripción/importe/fecha/referencias; nunca
  reduce el total por debajo de lo ejecutado. Total igual a ejecutado completa
  el plan. No se edita ni reabre un plan completado/cancelado en este tramo.
  Cada pago también avanza la versión; edición/cancelación/pago requieren la
  versión observada y rechazan cambios concurrentes con 409 `stale_plan`.
- Pagar registra un gasto nuevo o vincula un gasto existente completo y no usado,
  por importe no superior al pendiente, misma moneda y referencias indicadas.
  Vincular no modifica el evento, su categoría/fondo/ciclo ni los saldos.
  Registrar aplica todas las validaciones físicas/virtuales y atribución de 03.2.
  Referencias archivadas se conservan al leer/cancelar; nuevas selecciones y
  ejecuciones exigen referencias activas. Retry confirmado precede esa validación.
- Ingresos esperados solo se crean/editan/consultan/cancelan aquí. Su cobro,
  parciales de cobro, sobrecobros y reparto son MVP-04.1; se reutilizará el mismo
  objeto e historial. No automatismos ni cambios de ciclo al crear planes.
- REST: `GET /api/plans` devuelve planes, versiones y pagos; `POST /api/plans`
  recibe `{kind,currency,description,amount_minor,date,category_id,fund_id,account_id}`.
  `POST /api/plans/{id}` recibe esos datos + `version_id` (kind/moneda inmutables);
  `/cancel` recibe `{version_id}`; `/payments` recibe `{version_id,event_id}` para
  vincular o `{version_id,account_id,movement}` para registrar un gasto.
  No mezclar ambos modos. Mutaciones con Idempotency-Key y resultado `{id}`
  durable (id del plan al crear, id de revisión en las demás).
- 400 JSON/key; 404 plan ausente; 409 versión obsoleta, plan cerrado o gasto ya
  usado; 422 importe/fecha/referencia incompatibles, sobrepago o modo inválido;
  503 ocupado. Rechazo/fallo intermedio no deja evento, vínculo ni revisión.
- Migración nueva sobre 0007, sin editar migraciones previas. Tablas de planes
  versionados y vínculos append-only; tablas legacy `commitments`/
  `expected_incomes` se preservan sin reinterpretarlas como planes aprobados.
  Sin cambios a stack/dos libros ni dependencias nuevas.

Aceptación BL-05/08 ampliada: 100 PEN → pago 40 → pendiente 60; vincular gasto
existente no vuelve a descontarlo; cancelar conserva 40 ejecutados/60 cancelados.
Probar pago final, edición menor a ejecutado, USD incompatible, referencias
archivadas, doble vínculo con distintas keys, concurrencia, rollback, retry tras
reapertura y upgrade conservando resultados anteriores. E2E real incluye ambos
modos de arranque/aliases, respuesta perdida/reload y POST confirmado + GET fallido.
Liquidez 03.4, cobro 04.1, recurrencia, deshacer vínculos y correcciones excluidos.

### 03.2 · Contrato aprobado, 2026-12-08

El owner aprobó controles simultáneos por categoría/moneda, semana configurable,
fin de semana consecutivo configurable, límites explícitos versionados y sin
repetición; exceso avisa sin bloquear. El ajuste posterior sustituye la
atribución exclusivamente mensual por **ciclo presupuestario manual**:

- Recibir ingreso no inicia ciclo. `Iniciar ciclo` abre uno global (reportes
  siempre separados por moneda), cierra implícitamente el anterior y transfiere
  su restante de fondos de gasto (`monthly` legacy) a Sobrante en ambas monedas,
  atómicamente. Ahorros, patrimonio físico y Sin asignar no cambian.
- Conversiones/asignaciones posteriores son manuales; no se implementan
  conversiones ni automatización de reparto en 03.2.
- Cada movimiento nuevo conserva una atribución inmutable. Gastos registrados
  antes de abrir otro ciclo permanecen en el anterior, aun en la misma fecha.
  Para backdating se permite seleccionar un ciclo cuyo rango de días incluya
  la fecha; el día compartido de apertura puede pertenecer a ambos según
  elección explícita. No se categoriza ni atribuye retrospectivamente historia
  previa. La fecha efectiva y el reporte mensual calendario se conservan.
- La apertura usa hoy en timezone configurada, sin apertura futura/retroactiva.
  Antes del primer ciclo se conserva la proyección legacy. La primera apertura
  establece el corte de política sin revertir cierres calendario anteriores y
  conserva los saldos existentes; a partir de ella solo otra apertura cierra
  fondos de gasto. Se informa esta transición en UI.
- Los cierres manuales guardan transferencias virtuales inmutables; un gasto o
  aporte retroactivo que invalide un cierre ya ejecutado se rechaza, no lo
  reescribe. Un orden persistido resuelve operaciones de la misma fecha incluso
  con timestamps iguales, sin prometer solvencia física intradía.
- El calendario tiene versiones (inicio de semana, inicio/fin de weekend,
  días inclusivos 0=domingo…6=sábado). Cada control semanal/weekend guarda su
  intervalo completo y la versión usada. Se elige una fecha de referencia:
  semana que la contiene; weekend cuyo inicio cae en esa semana.
  Intervalos cruzan mes/año sin recorte ni prorrateo. Ciclo controla sus
  movimientos atribuidos; semana/weekend filtran además por fecha efectiva.
- Cambiar calendario no redefine controles guardados, que siguen consultables.
  Solapamientos distintos dentro del mismo tipo/categoría/moneda/ciclo se
  rechazan; versiones del mismo intervalo sí. Tipos distintos pueden coexistir.
  El límite del ciclo no es el presupuesto mensual calendario de 03.1.
- Se consulta cada control por separado y un total de gasto del ciclo contado
  una vez. Sin límite: restante nulo. No se suman consumos de controles.

Verificar cierres del mismo día, fronteras de calendario, rollback, concurrencia, migración y replay previo (BL-03/08).

Superficies REST implementadas:
- `GET /api/planning`: ciclos ordenados por apertura, calendario vigente y
  controles guardados (con intervalos/versiones de calendario inspeccionables).
- `POST /api/cycles` `{name,previous_id}` → `{id}`. `previous_id` es el ciclo
  activo observado (vacío para la primera apertura); 409 `stale_cycle` si cambió.
  Evita dos aperturas concurrentes con diferentes keys sobre la misma base.
- `POST /api/planning/calendar`
  `{week_start,weekend_start,weekend_end}` → `{id}`. Días enteros requeridos.
- `GET /api/planning/budgets` con `cycle_id,currency,kind` (`cycle|weekly|weekend`),
  `reference_date,calendar_id` para intervalos nuevos o `period_id` para un
  control guardado. Devuelve intervalo completo, filas exactas y
  `cycle_total_minor` contado una vez. No atribuye gastos históricos sin ciclo.
- `POST /api/planning/budgets`: campos de consulta + `category_id,amount_minor`
  → `{id}`. Un control guardado mantiene su intervalo aunque cambie calendario.
  409 `stale_calendar` o `overlapping_period`; 422 referencias/días/importe
  inválidos; categoría archivada no admite límites nuevos.
- Movimiento añade `cycle_id,omitempty`. Ausente conserva fingerprint de
  clientes previos; la atribución automática se persiste en la primera
  ejecución, nunca se recalcula en replay. Una key de movimiento legacy
  ejecutado antes de ciclos tampoco lo atribuye retrospectivamente.

Todas las mutaciones usan `recordOnce` con resultado durable. 400 key/JSON
inválido; 422 `invalid_cycle`, `invalid_calendar`, `invalid_period`, fechas,
moneda, categoría e importe; 409 reloj anterior al ciclo; 503 base ocupada.
Rollback abarca nuevo ciclo, cierre PEN/USD y deduplicación. La apertura no
crea eventos físicos. Los importes de cierre superiores a int64 se dividen en
legs virtuales int64 enlazadas al mismo ciclo, con total exacto.

### 03.1 · Contrato aprobado, 2026-12-08

Autorizado por el owner: categorías opcionales en gastos nuevos y presupuesto
explícito por categoría/moneda/mes calendario, **sin repetición automática**.
No se recategorizan eventos anteriores. Categorías sin moneda, reutilizables
en PEN/USD; tipo inmutable `expense` o `income` (03.1 solo categoriza gastos).
Nombre actual editable (1–100 caracteres, único), archivo irreversible en este
tramo, sin borrado; los reportes conservan la referencia y muestran el nombre
actual y el estado archivado. Archivo bloquea nuevas selecciones y cambios de
límite, no lecturas ni replay de escrituras confirmadas.

Cada cambio de límite positivo int64 añade una versión inmutable del mes
elegido, incluso pasado o futuro; la última versión es el límite consultado,
las anteriores quedan inspeccionables con timestamp de registro. Cambiar
diciembre no altera noviembre. No se elimina un límite en este tramo.
Sin límite: consumo visible y restante nulo («Sin presupuesto»), no cero.
Exceso no bloquea por presupuesto; restante negativo y aviso textual.
Siguen vigentes los controles de solvencia física/virtual de movimientos.

Superficies REST:
- `GET /api/categories`: incluye archivadas; `POST /api/categories`
  `{name,kind}` → `{category_id}`.
- `POST /api/categories/{id}` `{name,archived}` → `{category_id}`:
  renombrar o archivar, sin cambiar tipo ni reactivar.
- `POST /api/budgets` `{category_id,currency,month:"YYYY-MM",amount_minor}`
  → `{budget_version_id}`.
- `GET /api/budgets?currency=PEN&month=YYYY-MM`: categorías de gasto
  (incluso archivadas), consumo exacto, límite/restante nullable y versiones.
  Fila separada sin categoría, solo consumo. No sumar monedas.
- Movimiento existente añade `category_id,omitempty`. Omitido mantiene el
  fingerprint previo; solo gasto con categoría activa `expense`. Historial
  devuelve referencia/nombre actual sin modificar el evento.

Todas las mutaciones anteriores requieren Idempotency-Key y guardan resultado
atómicamente mediante `recordOnce`. Replay precede al estado archivado.
422: `invalid_name`, `invalid_kind`, `invalid_category`, `category_archived`,
`category_kind_mismatch`, `invalid_month`, `unsupported_currency`,
`invalid_amount`; 409: `name_taken`, `idempotency_conflict`;
400: `invalid_idempotency_key`, JSON inválido; 503: base ocupada.
Rechazo no escribe; error incierto conserva key/payload en la pestaña;
confirmación seguida de lectura fallida reintenta solo GET.

BL-01/02/08 se cubren en 03.1. Ejemplos: límite 300 PEN y gasto 80 →
consumo 80/restante 220; otro gasto 240 → 320/−20 con aviso; USD independiente;
mes sin límite → «Sin presupuesto»; límite 350 en el mismo mes → 320/30,
dos versiones y patrimonio intacto.

Inventario de recuperación desde este tramo: categorías/estado, referencias de
eventos, versiones mensuales y resultados idempotentes se agregan al esquema
existente. Fixture sintética de migración/reapertura; esto **no** implementa
export/restore ni verifica todavía recuperación por backup.

- Categorías se comparten con FT-09, sin API o catálogo duplicado.

## Validación manual: presupuesto mensual

Usar el [arranque local](../../README.md#arranque-local) con una base sintética nueva.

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

## Validación manual: liquidez

Usar el [arranque local](../../README.md#arranque-local) con una base sintética nueva.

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
