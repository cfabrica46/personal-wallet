# Hoja de ruta del MVP

Registro manual, local y de un solo usuario: saber dónde está el dinero, qué parte está reservada y cuánto se puede gastar. Separar ejecución, expectativa y planificación; presentar PEN y USD por separado. Una tasa transaccional no valora el patrimonio actual.

## Alcance y dependencias

| Capacidad | Resultado y dependencia |
|---|---|
| [MVP-01 · Tracker](specs/financial-tracker.md), FT-01–12 | Cuentas y aperturas, ingresos/gastos, traslados, cambios con comisión, correcciones, categorías, historial y dashboard por moneda. Base de dinero exacto, cierres, atomicidad y replay. El [contrato backend](specs/tracker-backend.md) define los efectos correctivos que consumen reportes y presupuestos. |
| [MVP-02 · Billetera](specs/patrimonial-wallet.md), PW-01–07 | Sobre el patrimonio físico, distribuir por propósito y moneda; grupos, reasignaciones, metas, hitos e historia. Los fondos de gasto cierran a Sobrante; redistribuirlo requiere una orden. |
| [MVP-03 · Presupuestos y liquidez](specs/budget-liquidity.md), BL-01–08 | **03.1** categorías compartidas con FT-09 y límites mensuales → **03.2** ciclos manuales y controles de ciclo/semana/weekend → **03.3** compromisos, esperados y pagos parciales vinculados a un gasto → **03.4** capacidad por moneda con horizonte, cobertura no reutilizable y buffer. BL-04 depende de correcciones del Tracker. |
| [MVP-04 · Distribución](specs/income-distribution.md), ID-01–07 | **04.1** cobrar el esperado de 03.3 o vincular un ingreso existente sin duplicarlo → **04.2** reglas versionadas y preview sobre ingreso ejecutado → **04.3** confirmación manual atómica con snapshot y replay. |
| [MVP-05 · Conciliación y recuperación](specs/reconciliation-recovery.md), RR-01–08 | **05.1** comparar observación con saldo al corte y resolver explícitamente; un ajuste depende del primitivo correctivo del Tracker → **05.2** export abierto, restauración comprobada y recorrido integrado. Las políticas abiertas se detallan en la spec. |

## Secuencia de entrega

La secuencia aprobada el 2026-12-08 prioriza terminar los backends de los MVP antes de retomar el frontend. La validación de un backend por API/SQLite y proceso real cubre solo esa capa. La entrega integrada requiere su interfaz, verificación por navegador y aceptación del owner.

La recuperación es transversal desde MVP-01: ampliar el [inventario](specs/reconciliation-recovery.md) y la fixture sintética desde 03.1 conforme aparecen nuevos registros y vínculos. Restaurar en destino vacío y contrastar IDs, saldos, historia y replay antes de depender de datos reales. Adelantar la entrega técnica requiere acuerdo explícito.

Esta hoja describe alcance y orden, no autoriza implementación. Consultar [STATUS](STATUS.md) para el tramo autorizado, aceptación y decisiones pendientes.

## Exclusiones

Sin anuncios ni cuotas artificiales de cuentas. Nombres, montos, prioridades y metas son datos configurables; siguen vigentes los límites de integridad y representación.
Fuera del MVP: cliente iOS nativo, integraciones bancarias, pagos/custodia, sincronización remota, valoración de inversiones a mercado, simulación what-if completa, IA en ejecución, AWS y dependencias de servicios externos.
