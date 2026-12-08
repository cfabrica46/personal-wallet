# MVP-05 · Conciliación, recuperación y cierre

Estado: base de desarrollo, 2026-12-08. No implementado. Modalidad B.
Fuentes: [dominio §§4/7/9](domain.md), [Tracker](financial-tracker.md),
[ADR-0002](../adr/0002-ledger-model.md) y
[hoja de ruta](../IMPLEMENTATION_ROADMAP.md).

## Objetivo y límites

Comparar lo registrado con lo observado sin inventar causas; resolver
explícitamente y conservar evidencia. Recuperar todo el estado financiero
en otra base vacía y comprobar continuidad, no solo que el JSON se lee.
I1–I9 aplican según la operación. Sin sincronización, merge sobre datos
existentes, bancos, borrado de historia ni copias remotas automáticas.
Hasta recuperación verificada, únicamente datos sintéticos.

## 05.1 · Observación y resolución

1. Seleccionar cuenta, corte e importe observado; guardar observación,
   saldo registrado comparado y diferencia. No crear movimiento.
2. Mostrar diferencias y advertir que un ajuste puede duplicar el efecto de
   una compra si luego se registra esa misma compra como gasto.
3. Resolver explícitamente por nota explicativa o ajuste con motivo y vínculo.
   El ajuste requiere el primitivo del Tracker, no SQL financiero alternativo.
4. Revalidar el estado al resolver. Conservar corte original y cambios de
   contexto; resolución y ajuste, cuando corresponda, son atómicos.

Decisiones bloqueantes: corte de cierre diario frente a instante observado
(el ledger usa fechas, no orden intradía), fecha efectiva de ajuste, observación
obsoleta por nuevas escrituras o backdating, evidencia para explicación,
observaciones negativas y admisión de varias observaciones abiertas.
Una observación negativa nunca habilita un ajuste que sobregire la cuenta.
Un ajuste válido puede exponer sin asignar negativo: mostrarlo, no esconderlo.

## 05.2 · Export y recuperación

El inventario se mantiene desde el primer tramo de MVP-03:

| Familia | Información que debe sobrevivir |
|---|---|
| Configuración | Timezone, periodos, buffers y versiones/vigencias que se acuerden. |
| Ledger físico | Cuentas/metadatos/ciclo de vida, eventos, legs, fechas, motivos y vínculos correctivos. |
| Ledger virtual | Fondos, grupos, metas, operaciones y procedencia legacy; los cierres derivados se reconstruyen sin duplicarlos. |
| Planificación | Categorías, presupuestos/vigencias, compromisos e ingresos esperados con estados y cobros/pagos vinculados. |
| Distribución | Reglas/versiones, repartos, líneas y snapshot que explica cada aporte ejecutado. |
| Conciliación | Observaciones, cortes, comparaciones, resoluciones y ajustes/notas vinculados. |
| Continuidad | IDs, claves, payloads normalizados y resultados de idempotencia necesarios para replay seguro. |

Export abierto y versionado desde una vista consistente del estado; preservar
enteros exactos, referencias y timestamps. No exportar credenciales, logs,
sessionStorage ni borradores del navegador. Los archivos del usuario no van
al repositorio.

Import solo en destino vacío, validando formato/versión, límites numéricos,
referencias, monedas, unicidades e invariantes según tipo de evento.
No rechazar automáticamente una sobreasignación legítimamente expuesta por
un ajuste. No importar mediante las APIs de alta que regenerarían IDs/eventos.
La restauración debe terminar completa o dejar un destino utilizable vacío;
acordar mecanismo de publicación/rollback antes de implementar.

Pendientes técnicos: formato y compatibilidad de versiones; definición de
destino vacío (incluidos datos de sistema); límites de archivo; tratamiento
de fixtures legacy; snapshot consistente ante escritura; controles de
integridad y errores; interfaz local UI/CLI y manejo seguro de archivos.
CSV aislado no basta para recuperar relaciones e idempotencia.

## Aceptación propuesta

U = dominio; I = SQLite/API/proceso; E = navegador; M = owner. No ejecutadas aún.

| ID / invariantes | Resultado exigido | Verificación prevista |
|---|---|---|
| RR-01 · I3/I8 · AC6 | Registrado 100 PEN, observado 92 al corte aprobado: diferencia −8, sin evento adicional hasta resolución. | U/I/E/M |
| RR-02 · I4/I7/I8 | Ajustar −8 con motivo deja 92, conserva observación/original/enlace. Retry o dos resoluciones concurrentes generan como máximo un ajuste. | I/E/M |
| RR-03 · I7/I8 | Explicar con evidencia conforme a política no crea ajuste. Cambio relevante desde observación exige tratamiento explícito de obsolescencia, sin aplicar ciegamente diferencia antigua. | I/E/M |
| RR-04 · I2/I8 · AC9 | Advertencia de doble registro visible. Ajuste no sobregira cuenta; sobreasignación permitida por corrección se muestra como alerta, no se borra. No se promete detección automática de compras iguales. | U/I/E/M |
| RR-05 · I1/I4/I7 | Exportar fixture integrada, restaurar en base nueva, reiniciar: mismos IDs, historia, saldos, presupuestos, pendientes, aportes y conciliaciones. Retry de operación anterior devuelve su resultado sin duplicación. | I/E/M |
| RR-06 · I1/I4 | Destino no vacío, archivo inválido/truncado, versión no soportada, referencias rotas o fallo intermedio: rechazo y ausencia de import parcial; origen intacto. | I; E si interfaz UI |
| RR-07 · I2/I4/I6 | Reconstruir cierres mensuales tras restore no duplica Sobrante. Comparar por moneda y propósito, no solo saldo patrimonial global. | U/I/E/M |
| RR-08 · I1–I9 | Planificar → cobrar → distribuir → pagar → conciliar → exportar/restaurar produce estados equivalentes verificables. Datos sintéticos, incluyendo PEN/USD y corrección retroactiva. | I/E/M integrado |

## Validación y aprendizaje

Preparar base sintética descartable con actividades 03/04, ajustes y operaciones
legacy soportadas. Exportar sin borrar origen; restaurar en ruta nueva vacía y
comparar el inventario anterior. Conservar origen hasta aceptación del owner.
Close/reopen, build y export exitoso no prueban restauración ni crash durability.

Entregar comandos concretos cuando exista interfaz; ejecutar antes el E2E
de los modos README y controles negativos financieros/de origen. No usar
la sesión manual del owner como primer ensayo. Aprendizaje: reconstruir
la diferencia desde el corte y explicar cómo una corrección cambia el informe
sin borrar la historia; verificar replay después de restaurar.
