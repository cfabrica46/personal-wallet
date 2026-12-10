# Personal Wallet — Alcance MVP y entregas

Estado: estrategia vertical acordada y decisiones de dominio incorporadas.
No es autorización para implementar código; cada incremento requiere alcance aprobado.

## Fuentes y responsabilidades

- [Contexto maestro](../../CONTEXTO_MASTERO.md): documento semilla histórico,
  no spec aprobada. iOS/Swift, distribución sin confirmación y fases originales
  quedan subordinados a decisiones posteriores.
- [Contexto sanitizado](../PRODUCT_CONTEXT.md) y requisitos ampliados de las
  sesiones: necesidades de registro, reservas, budgets y liquidez.
- [Dominio](domain.md): fuente principal de invariantes y políticas compartidas.
- Specs de feature: contratos progresivos de flujos, errores y aceptación.
- [ADRs](../adr/): arquitectura aprobada; [STATUS](../STATUS.md): avance/evidencia.

La aprobación de la estrategia no resuelve las reglas marcadas pendientes en
dominio. No crear specs exhaustivas de las entregas futuras.

## Objetivo y límites

Aplicación web responsive, single-user, manual-first y local: responder dónde
está el dinero, qué está reservado y qué capacidad de gasto existe. Separar
actual, esperado y planificado. PEN/USD con totales por moneda, sin inventar
cotizaciones ni reutilizar una tasa transaccional como valoración actual.

Sin publicidad ni cuotas artificiales de cuentas; sí límites de integridad
y representación numérica. Montos, nombres, categorías, prioridades y metas
del usuario son configuración/datos, nunca constantes de negocio.

Se mantienen Go/REST, React/TypeScript/Vite y SQLite, sin rediseño. Fuera del MVP:
iOS nativo, bancos/pagos/custodia, sync remoto, inversiones con valoración de
mercado, what-if completo, AI runtime, AWS y servicios externos obligatorios.
Simulación y aprendizaje cloud/AI permanecen como opciones futuras, no requisitos.

## Entregas verticales y trazabilidad

La estrategia original era vertical UI → API → dominio → persistencia.
**Cambio de secuencia aprobado por el owner, 2026-12-08:** terminar primero
los backends de los MVP y posponer deliberadamente el frontend. Este incremento
incluye solo MVP-04 backend/API/SQLite; no autoriza MVP-05. Validar por API y
ejecutable real no equivale a validar una UI ni cerrar la entrega integrada.

| Requisito | Entrega / resultado | Dependencias y límites |
|---|---|---|
| MVP-01 | **Financial Tracker:** cuentas, aperturas, income/expense, transfers/conversions, correcciones e historial; dashboard actual por moneda | [Spec](financial-tracker.md). Money seguro, historia, currency enforcement, idempotency y atomicidad desde el inicio |
| MVP-02 | [Billetera patrimonial](patrimonial-wallet.md): cuentas virtuales globales por moneda, grupos, aportes, reasignaciones, historial, metas e hitos; cuentas mensuales con cierre a Sobrante | Patrimonio solo físico. Sobrante conserva el destino hasta que se gasta o redistribuye explícitamente |
| MVP-03 | [Budget and Liquidity Manager](budget-liquidity.md): categorías, budgets mensuales, periodos semanales/weekend configurables, commitments, buffer, disponible/shortfall | Expected income básico para el horizonte. Resolver solapamientos y cobertura parcial/no reutilizable de reservas |
| MVP-04 | [Income Distribution](income-distribution.md): esperado/recibido, reglas versionadas, preview, insuficiencia y confirmación manual | Resolver bases porcentuales, prioridad, ingresos extraordinarios/parciales y previews obsoletos; no reescribir aportes |
| MVP-05 | [Reconciliation, recovery y cierre](reconciliation-recovery.md): observaciones, diferencias, resolución auditable, export abierto y recuperación comprobada | Resolver checkpoints, fechas, datos obsoletos y observaciones negativas; validar flujos integrados |

Recovery es transversal: planificar desde MVP-01 y comprobar export/restauración
antes de permitir dependencia de datos reales. MVP-05 consolida ese trabajo,
no habilita posponer toda protección de datos hasta el final.

La [hoja de ruta MVP-03–05](../IMPLEMENTATION_ROADMAP.md) define la secuencia
y puertas de entrada/salida. Las nuevas specs son bases progresivas con
decisiones pendientes, no afirmaciones de implementación ni contratos finales.
Excepción ya concretada: **03.1** tiene contrato aprobado e implementación de
categorías de gasto y presupuestos mensuales; aceptación manual pendiente.
**03.2** incorpora por aprobación posterior ciclos manuales, cierre de fondos
al iniciar otro ciclo y controles semanales/weekend coexistentes; ver contrato
y evidencia en la spec y STATUS; aceptado por el owner el 2026-12-08.
**03.3** añade planes versionados, pagos parciales y vínculo único a gastos
existentes; esperados sin cobro. Implementado y aceptado por el owner el 2026-12-08.
**03.4** añade liquidez conservadora por moneda, horizonte inclusivo,
cobertura compartida y buffer versionado. Implementado; aceptación owner pendiente.
No equivale a MVP-03 completo.

**MVP-01:** transferencias físicas implementadas con UI; aceptación manual pendiente.
El [incremento backend](tracker-backend.md) implementa conversiones/comisiones,
reversas/ajustes de apertura, edición/archivo físico, categorías de ingreso,
historial global y reportes por moneda, incluido BL-04 backend. Migración 0010.
Estas capacidades nuevas no tienen todavía UI ni aceptación manual; el dashboard
visual y el recorrido integrado FT-01–12 siguen pendientes. No cierra el Tracker.

**MVP-04 backend:** 04.1 cobros parciales/vínculos; 04.2 reglas versionadas y
preview de base común; 04.3 confirmación atómica con snapshot/retry. Implementado
con migración 0011; evidencia y límites en STATUS y spec. Frontend pospuesto,
aceptación owner pendiente; no MVP-04 integrado ni recuperación verificada.

## Aceptación y delegación

- Una spec de feature contiene alcance/exclusiones, decisiones, flujos, errores,
  criterios con IDs, invariantes referenciados, pruebas y recorrido manual.
- Trazabilidad: requisito MVP → criterio de feature → invariantes → tests reales
  y escenario manual. No hace falta una matriz separada.
- El owner aprueba decisiones materiales/spec; el agente ejecuta el incremento
  autorizado completo, sin aprobación por cada detalle rutinario.
- Cierre: evidencia automática, learning checkpoint, validación manual del owner,
  feedback y documentación afectada. Tests PASS no equivalen a aceptación humana.
- Antes de recuperación verificada, demos y validación solo con datos sintéticos.
  No declarar usable para reemplazar el registro financiero actual.
