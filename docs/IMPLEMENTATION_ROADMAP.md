# Hoja de ruta · MVP-03 a MVP-05

Checkpoint de planificación: 2026-12-08; base inspeccionada `39be17f`.
Alcance autorizado de este checkpoint: documentación base, no código.
Modalidad B; C3/U3/R3 para el conjunto por cruce UI/API/datos y políticas
financieras aún abiertas. La aprobación del plan no aprueba cada alternativa.

Actualización de secuencia 2026-12-08: owner aprobó implementar todo MVP-04
solo backend/API/SQLite, con frontend deliberadamente pospuesto hasta terminar
los backends de los MVP. 04.1–04.3 implementados con contrato en su spec;
aceptación owner pendiente. MVP-05 no está autorizado en este incremento.
La validación backend no cierra la entrega UI integrada.

## Punto de partida y secuencia

Actualización 2026-12-08: **03.1–03.4 implementados; 03.2/03.3 aceptados por el owner,
aceptación manual de 03.1/03.4 pendiente**. El owner añadió ciclo presupuestario manual,
cierre de fondos al iniciar el siguiente y pertenencia inmutable de gastos;
se mantienen periodos completos y controles coexistentes en su
[contrato](specs/budget-liquidity.md).
Las restricciones documentales del checkpoint inicial no representan el alcance
posteriormente autorizado de 03.1. Evidencia vigente en [STATUS](STATUS.md).

Existen cuentas/aperturas, ingresos/gastos y billetera virtual. MVP-02 espera
aceptación manual; MVP-01 no está completo. Las tablas de 0001 no equivalen a
features implementadas. Stack y dos libros permanecen como en ADR-0001/0002.

| Orden | Incremento | Salida útil / dependencia |
|---|---|---|
| 1 | [03.1](specs/budget-liquidity.md) | Gasto categorizado y presupuesto mensual; compartir categorías con FT-09. |
| 2 | 03.2 | Ciclos manuales y controles de ciclo/semana/weekend coexistentes. Implementado y aceptado por el owner. |
| 3 | 03.3 | Compromisos/esperados versionados; pagos parciales y vínculo único de gastos. Implementado y aceptado por el owner, sin cobro. |
| 4 | 03.4 | Disponible/desglose conservador, cobertura compartida, horizonte inclusivo y buffer. Implementado; aceptación owner pendiente. |
| 5 | [04.1](specs/income-distribution.md) | Backend implementado: cobro parcial/enlazado sin duplicar ingreso; UI pospuesta. |
| 6 | 04.2 | Backend implementado: reglas versionadas y preview sin escrituras; UI pospuesta. |
| 7 | 04.3 | Backend implementado: confirmación atómica/idempotente con snapshot; UI pospuesta. |
| 8 | [05.1](specs/reconciliation-recovery.md) | Observación y resolución; ajustes dependen del primitivo de corrección de Tracker. |
| 9 | 05.2 | Recuperación verificada y recorrido integrado. |

Recovery es transversal: mantener su inventario y fixture evolutiva desde 03.1.
Se puede adelantar su entrega técnica por acuerdo explícito, no esperar al cierre
para descubrir qué datos faltan. Transferencias/conversiones y resto de
Tracker no se incluyen silenciosamente; coordinar sus dependencias concretas.

## Puerta de entrada por incremento

1. Leer STATUS y la sección del tramo; inspeccionar Git/código sin borrar trabajo.
2. Resolver en una discusión acotada sus decisiones bloqueantes mediante
   ejemplos sintéticos con resultados numéricos. U3 termina con decisión o
   bloqueo explícito, no con implementación de una interpretación arbitraria.
3. Registrar decisiones en la spec y reglas compartidas en dominio; ADR solo
   si cambia una decisión técnica significativa. Aprobar alcance y modalidad.
4. Fijar criterios con IDs, rutas/payloads, estados/errores, concurrencia,
   migración y prueba manual. No diseñar exhaustivamente todos los tramos futuros.
5. Implementar verticalmente, reutilizando servicios y contratos existentes.

Las specs son bases progresivas, no evidencia de aceptación. 03.1/03.2 ya tienen
contratos aprobados; 03.3 concretó estados, parciales y vinculación de planes.
03.4 tiene contrato conservador aprobado; tras su validación acordar 04.1,
sin autorización automática para cobro/reparto.

## Verificación y salida por incremento

- TDD selectivo para invariantes/transiciones; exactitud y monedas, fechas,
  rollback inducido, concurrencia y replay tras reinicio.
- Migraciones nuevas desde 0005 y compatibilidad de retry de clientes previos.
- Desde `server/`: `go test -race -count=1 ./...`, `go build ./...`,
  `go vet ./...`, `go mod verify`, `gofmt -l cmd internal`.
- Desde `web/`: `npm test`, `npm run build`, `npm run test:e2e`.
  Chromium real: compilado/Vite × IP/localhost para comportamiento afectado;
  mantener pruebas negativas de Host/Origin y fronteras financieras.
- Skills UI al diseñar/revisar interfaz; no sustituyen E2E. No hay rediseño
  ni nueva dependencia autorizados por esta hoja de ruta.
- Handoff: funcionalidad nueva/corregida y demás disponible, comandos/URLs,
  pasos sintéticos/resultados, evidencia real, exclusiones y límites.
  Si falla E2E, señalar bloqueo; aceptación del owner siempre se registra aparte.
- Aprendizaje por tramo: símbolos, ejecución UI→API→transacción→consulta,
  decisiones y diagnóstico. DIA y actualización selectiva de README/STATUS/spec.
- Revisar diff y Git, proponer archivos/mensaje de commit; sin staging, commit,
  push ni uso de datos reales sin autorización.

## Fuera de este checkpoint

Sin implementación, pruebas de aplicación nuevas, aceptación manual ni garantía
de recuperación. Las pruebas y recorridos de las specs son requisitos futuros.
Las decisiones ya asentadas en dominio no se reabren por conveniencia técnica.
