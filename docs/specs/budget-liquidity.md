# MVP-03 · Presupuestos y liquidez

Estado: 03.1–03.4 aprobados e implementados, 2026-12-08.
03.2/03.3 aceptados por el owner; aceptación manual de 03.1 pendiente.
03.4 sin aceptación manual todavía. Cada contrato aprobado delimita su tramo;
no autoriza futuras entregas. Modalidad B.
Fuentes: [dominio](domain.md), [MVP](mvp.md),
[Tracker](financial-tracker.md) y [hoja de ruta](../IMPLEMENTATION_ROADMAP.md).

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

## Decisiones necesarias antes de cada tramo

| Tramo | Propuesta o alternativas pendientes | Condición de salida |
|---|---|---|
| 03.1 | Aprobado: categoría opcional, límite explícito por mes/moneda sin repetición, versiones de límite, renombrado y archivo sin borrar historia, exceso con aviso. | Contrato abajo; implementación y validación en STATUS. Aceptación manual pendiente. |
| 03.2 | Aprobado: ciclo manual, cierre de fondos al abrir el siguiente, atribución inmutable, controles de ciclo/semana/weekend coexistentes y calendario versionado. | Implementado y aceptado por el owner. Evidencia en STATUS. |
| 03.3 | Aprobado: pagos parciales, gasto completo para un compromiso, modificaciones auditables y cancelación del remanente. Esperados sin cobro en este tramo. | Implementado y aceptado por el owner. Cobro se resolverá en 04.1 sobre el mismo plan. |
| 03.4 | Aprobado: cuentas líquidas menos todos los fondos protegidos, cobertura única por vencimiento/creación, horizonte inclusivo/vencidos y buffer versionado. | Implementado; pruebas en evidencia abajo. Aceptación manual pendiente. Cobros parciales se resolverán en 04.1. |

El contrato 03.4 sustituye la fórmula provisional anterior de dominio §6.
No excluir íntegramente un compromiso por tener un fondo con algún saldo.
No confundir una simulación de capacidad con garantía de solvencia futura.

## Aceptación propuesta y trazabilidad

U = dominio; I = SQLite/API; E = navegador real; M = owner con datos sintéticos.
Son criterios de aceptación; la evidencia ejecutada de 03.1–03.4 se detalla
abajo. BL-04 backend se incorpora en el [contrato Tracker backend](tracker-backend.md);
su integración UI y aceptación manual siguen pendientes.

| ID / invariantes | Escenario y resultado exigido | Verificación prevista |
|---|---|---|
| BL-01 · I1/I3 | Límite 300 PEN, gasto categorizado 80: consumido 80, restante 220. Aperturas, ingresos, aportes y transferencias no son consumo. USD separado. | U/I/E/M: 03.1 |
| BL-02 · I7 | Gasto anterior sin categoría permanece visible. Categoría incompatible se rechaza sin evento. No modificar silenciosamente un gasto ejecutado para categorizarlo. | I/E/M: 03.1 |
| BL-03 · I1/I7 | Gasto único de 20 incluido en controles mensual/semanal, si se aprueban sublímites: cada control muestra 20; total agregado sigue 20. Fronteras de mes/año y timezone explícitas. | U/I/E/M: 03.2 |
| BL-04 · I7 | AC14–15: corrección efectiva en el mes original cambia ese mes; en otro mes mantiene consumo original y muestra efecto correctivo en el nuevo. Mes/semana/weekend aplican la fecha de cada efecto; ciclo compatible de la reversa, original inmutable. | Backend U/I implementado: `TestBackendCorrectionPeriodsCategoriesAndFilters`, `TestBackendReverseFundAndCycleAttribution`. UI/E/M nuevos pendientes. |
| BL-05 · I3/I4 | Crear/cancelar plan no cambia patrimonio ni saldo virtual. Pagar compromiso de 80 genera/vincula un solo gasto de 80; retry devuelve resultado original. | I/E/M: 03.3 |
| BL-06 · I2/I3 | Compromisos 80 y 70 comparten fondo elegible de 100: máximo 100 cubiertos, 50 sin cubrir. La reserva no puede reutilizarse para cada obligación. | U/I/E/M: 03.4 |
| BL-07 · I1/I3 | Mostrar disponible negativo como déficit, nunca truncarlo a cero. Sin próximo ingreso, vencidos y vencimiento en día de cobro siguen la política aprobada. | U/I/E/M: 03.4 |
| BL-08 · I4/I9 | Cero/importe inválido, moneda incompatible, referencia inválida, conflicto de key o fallo intermedio: error explícito sin ejecución parcial. Concurrencia y restart/retry no duplican gasto. | U/I/E |

## Contratos técnicos por incremento

### 03.4 · Contrato aprobado, 2026-12-08

Owner aprobó la propuesta de liquidez conservadora y autorizó implementación.
Modalidad B, C3/U2/R3: UI/API/persistencia y capacidad financiera. Aprendizaje:
separar saldo físico, restricción de propósito y obligación pendiente.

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
Modalidad B, C3/U2/R3. Aprendizaje: plan → ejecución única → pendiente derivado.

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

### 03.2 · Contrato aprobado y plan de implementación, 2026-12-08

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

Plan vertical: migración posterior a 0006 con ciclos, atribuciones, calendario,
versiones de límites, resultados idempotentes y orden de operaciones; servicios
transaccionales/replay; REST JSON estricto; panel integrado sin rediseño;
pruebas de mismo día, frontera calendario, conservación, rollback/concurrencia,
upgrade/retry anterior, monedas y E2E compilado/Vite × aliases loopback.
BL-03/08 se amplían con estos casos. C3/U2/R3, modalidad B. No 03.3/03.4.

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
dos versiones y patrimonio intacto. BL-04 depende de correcciones del Tracker,
no incluidas. No se implementan 03.2–03.4 ni filtros/dashboard completo FT-09.

Inventario de recuperación desde este tramo: categorías/estado, referencias de
eventos, versiones mensuales y resultados idempotentes se agregan al esquema
existente. Fixture sintética de migración/reapertura; esto **no** implementa
export/restore ni verifica todavía recuperación por backup.

- Categorías se comparten con FT-09, sin API o catálogo duplicado.
- Superficies propuestas: presupuestos por periodo, compromisos, ingresos
  esperados, configuración de periodos/buffer y consulta de liquidez con
  desglose y fecha de cálculo. Rutas y payloads exactos se acuerdan por tramo.
- Dinero JSON como strings de unidades menores; Go/SQLite exactos. Mutaciones
  financieras usan la deduplicación existente, preservando replay anterior.
- Nuevas migraciones sobre 0005; no editar 0001. Su índice de presupuesto único
  puede requerir evolución si se aprueban sublímites. Añadir restricciones y
  pruebas a partir del contrato, no inferir semántica desde tablas existentes.
- El rechazo distingue validación de rechazo financiero y fallo incierto.
  UI conserva datos/key ante incertidumbre; POST confirmado + GET fallido
  solo reintenta consulta. Determinar códigos/fields antes de implementar.

## Validación y aprendizaje

### Evidencia 03.4 · 2026-12-08

- BL-06/07/08: `ledger/liquidity_test.go` cubre fórmula normal/mixta,
  cobertura compartida y prioridad estable, horizonte inclusivo, atrasados,
  ausencia de próximo ingreso, frontera UTC/Lima, PEN/USD, agregados >int64,
  parciales/cancelación y cierre a Sobrante sin reutilizar fondos.
  Buffer: validación/append-only, rollback, competencia, reopen/retry y conflicto.
- `httpapi/liquidity_test.go`: contrato, rechazo Host/Origin/JSON/key/inputs
  y ausencia de eventos al configurar/consultar. `sqlite/db_test.go`: upgrade
  desde 0008 conserva planes/replay y buffer legacy sin reinterpretarlo.
- `web/tests/e2e/liquidity.spec.ts`: **3/3 PASS**, mixto/cobertura/horizonte,
  respuesta perdida tras commit/reload/retry, intento no recibido que luego
  rechaza por versión obsoleta con campos conservados, y éxito + GET fallido
  sin repetir escritura. `liquidity-flow.ts`/`origins.spec.ts` verifican buffer,
  déficit y USD en compilado/Vite × IP/localhost.
- Go race/build/vet/mod verify, formato y npm test/build PASS. Suite completa
  final **24/24 Chromium PASS**. Capturas 375px/desktop inspeccionadas.
  Sin gran volumen/WCAG completa/otros navegadores ni backup/restore.
  [Checklist manual 03.4](../../README.md#validación-de-mvp-034-datos-ficticios--aceptación-pendiente)
  pendiente de observados del owner. BL-04 sigue diferido al Tracker.

### Evidencia 03.3 · 2026-12-08

- BL-05/08: `ledger/plans_test.go` verifica parciales, cancelación del remanente,
  cierre mediante pago/edición, vínculo sin segundo descuento, límites int64,
  versiones obsoletas, moneda/referencias, solvencia y atribución de ciclo.
  Incluye rollback inducido tras evento/revisión, competencia sobre un plan
  y por el mismo evento entre planes, reopen/retry y conflicto de payload.
- `httpapi/plans_test.go`: JSON/key, rutas y rechazo de orígenes sin eventos.
  `sqlite/db_test.go`: upgrade desde 0007 conserva replay/ciclo y tablas legacy,
  sin reinterpretar sus planes, y comprueba foreign keys.
- `web/tests/e2e/plans.spec.ts`: respuesta perdida al crear/pagar, reload/retry,
  POST confirmado + fallo GET sin repetir escritura, rechazo con campos/foco
  restaurados tras un envío que no llegó al servidor, incompatibilidad y archivo.
  `plans-flow.ts` / `origins.spec.ts`: registrar/vincular/cancelar y esperado USD
  en compilado/Vite × IP/localhost. Capturas móvil/desktop inspeccionadas.
- Go race/build/vet/mod verify, formato y npm test/build PASS. Suite completa
  final **21/21 Chromium PASS** en ese incremento. Sin garantía WCAG completa,
  otros navegadores, gran volumen ni backup/restore.
  [Checklist manual](../../README.md#validación-de-mvp-033-datos-ficticios--aceptada)
  aceptado por el owner el 2026-12-08. BL-06/07 se entregan en 03.4;
  cobro de esperados no implementado. Diagnóstico y recorrido en STATUS.

### Evidencia 03.2 · 2026-12-08

- BL-03/08 y PW-06: `server/internal/ledger/cycles_test.go` cubre gasto abril
  en ciclo marzo, calendario mensual separado, límites coexistentes/total único,
  cierre PEN/USD, ahorro/Sin asignar conservados, income sin apertura,
  mismo día, backdating inválido, rollover mayor a int64, Lima/año nuevo,
  rollback, concurrencia, reapertura/retry, versiones e identidad estable.
- `httpapi/planning_test.go`: rutas, key/JSON/días inválidos, stale cycle,
  origen hostil y ausencia de eventos físicos. `sqlite/db_test.go` conserva
  replay de 0002/0005 y añade upgrade desde 0006 con límite mensual previo.
- `web/tests/e2e/planning.spec.ts`: confirmación/cancelación, apertura con
  respuesta perdida y reload/retry, GET fallido tras POST confirmado sin
  repetir escritura, calendario, límites/solapamiento y controles guardados.
  `planning-flow.ts` / `origins.spec.ts`: gasto de ciclo, límite semanal,
  cierre y consulta anterior en compilado/Vite × IP/localhost.
- `go test -race -count=1 ./...`, build/vet/mod verify, npm test/build:
  PASS. `npm run test:e2e`: **18/18 Chromium PASS**; screenshots móvil/desktop
  inspeccionados. No cobertura WCAG completa, Safari/Firefox ni backup/restore.
  [Manual owner](../../README.md#validación-de-mvp-032-datos-ficticios--aceptada)
  aceptado el 2026-12-08. Este checkpoint no incluía 03.3/03.4; la evidencia
  posterior de 03.3 se registra por separado arriba. BL-04/06/07 siguen diferidos.

### Evidencia 03.1 · 2026-12-08

- BL-01/02/08: `server/internal/ledger/budgets_test.go`, pruebas HTTP
  `server/internal/httpapi/budgets_test.go`, migración/replay de
  `server/internal/sqlite/db_test.go`. Rechazos, lifecycle, minor units exactos,
  límites por moneda/mes, snapshot, rollback, concurrencia y reapertura.
- `web/tests/e2e/budgets.spec.ts`: retry tras reload de categoría/límite/gasto,
  versiones, archivo, input/foco y POST confirmado con GET fallido;
  `origins.spec.ts`: flujo nuevo en compilado/Vite × IP/localhost.
- Go race/build/vet/mod verify y npm test/build/E2E completos PASS;
  [detalle y límites](../STATUS.md). Chromium 16/16, no conformidad WCAG
  completa ni otros navegadores. [Manual reproducible](../../README.md#validación-de-mvp-031-datos-ficticios--aceptación-pendiente)
  pendiente de observados del owner.
- BL-04–07 y el recorrido integrado siguiente son **futuros**; BL-04 depende
  de correcciones. No inferir implementación de 03.2–03.4 o restauración.

Recorrido manual previsto: crear categoría/límite → gastar 80 → verificar 220
restantes → crear compromiso sin cambio patrimonial → pagar una vez → revisar
desglose de liquidez, también USD. Completar importes esperados de liquidez
cuando se apruebe su fórmula; no presentar hoy ese recorrido como ejecutable.
Antes del handoff: unit/integración, seguridad negativa y browser de los modos
README. Aprendizaje: seguir `RecordMovement` hasta el consumo de presupuesto;
diagnosticar con fecha efectiva, categoría y moneda antes del saldo actual.
