# MVP-03 · Presupuestos y liquidez

Estado: 03.1 aprobado e implementado, aceptación manual pendiente, 2026-12-08.
03.2–03.4 siguen como base de desarrollo, no implementados. La aprobación del
plan no resuelve las decisiones pendientes enumeradas aquí. Modalidad B.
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
| 03.2 | Presupuestos excluyentes frente a mensual con sublímites. Días soportados del fin de semana, cruce de mes y vigencia de configuración. | Límites de cada periodo y gasto compartido entre controles definidos sin doble conteo agregado. |
| 03.3 | Cobros/pagos parciales, vinculación de eventos existentes, modificación/cancelación tras ejecución parcial y referencias archivadas. | Estados y transiciones compartidos con MVP-04; ningún plan ejecutado dos veces. |
| 03.4 | Interacción de cuentas `liquid/reserved` con propósitos globales, asignación de cobertura entre compromisos competidores, horizonte inclusivo/exclusivo, vencidos y esperados atrasados o parciales. | Fórmula con desglose validada con dinero en cuentas mixtas y reservas insuficientes. |

La fórmula provisional de dominio §6 **no es contrato ejecutable**. Tampoco
excluir íntegramente un compromiso por tener un fondo con algún saldo.
No confundir una simulación de capacidad con garantía de solvencia futura.

## Aceptación propuesta y trazabilidad

U = dominio; I = SQLite/API; E = navegador real; M = owner con datos sintéticos.
Son obligaciones futuras, no evidencia de pruebas realizadas.

| ID / invariantes | Escenario y resultado exigido | Verificación prevista |
|---|---|---|
| BL-01 · I1/I3 | Límite 300 PEN, gasto categorizado 80: consumido 80, restante 220. Aperturas, ingresos, aportes y transferencias no son consumo. USD separado. | U/I/E/M: 03.1 |
| BL-02 · I7 | Gasto anterior sin categoría permanece visible. Categoría incompatible se rechaza sin evento. No modificar silenciosamente un gasto ejecutado para categorizarlo. | I/E/M: 03.1 |
| BL-03 · I1/I7 | Gasto único de 20 incluido en controles mensual/semanal, si se aprueban sublímites: cada control muestra 20; total agregado sigue 20. Fronteras de mes/año y timezone explícitas. | U/I/E/M: 03.2 |
| BL-04 · I7 | AC14–15: corrección efectiva en el mes original cambia ese mes; en otro mes mantiene consumo original y muestra efecto correctivo en el nuevo. | U/I/E/M; E depende de correcciones del Tracker |
| BL-05 · I3/I4 | Crear/cancelar plan no cambia patrimonio ni saldo virtual. Pagar compromiso de 80 genera/vincula un solo gasto de 80; retry devuelve resultado original. | I/E/M: 03.3 |
| BL-06 · I2/I3 | Compromisos 80 y 70 comparten fondo elegible de 100: máximo 100 cubiertos, 50 sin cubrir. La reserva no puede reutilizarse para cada obligación. | U/I/E/M: 03.4 |
| BL-07 · I1/I3 | Mostrar disponible negativo como déficit, nunca truncarlo a cero. Sin próximo ingreso, vencidos y vencimiento en día de cobro siguen la política aprobada. | U/I/E/M: 03.4 |
| BL-08 · I4/I9 | Cero/importe inválido, moneda incompatible, referencia inválida, conflicto de key o fallo intermedio: error explícito sin ejecución parcial. Concurrencia y restart/retry no duplican gasto. | U/I/E |

## Contrato técnico a cerrar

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
- BL-03–07 y el recorrido integrado siguiente son **futuros**; BL-04 depende
  de correcciones. No inferir implementación de 03.2–03.4 o restauración.

Recorrido manual previsto: crear categoría/límite → gastar 80 → verificar 220
restantes → crear compromiso sin cambio patrimonial → pagar una vez → revisar
desglose de liquidez, también USD. Completar importes esperados de liquidez
cuando se apruebe su fórmula; no presentar hoy ese recorrido como ejecutable.
Antes del handoff: unit/integración, seguridad negativa y browser de los modos
README. Aprendizaje: seguir `RecordMovement` hasta el consumo de presupuesto;
diagnosticar con fecha efectiva, categoría y moneda antes del saldo actual.
