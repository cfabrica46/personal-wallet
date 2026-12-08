# MVP-04 · Cobros y distribución de ingresos

Estado: base de desarrollo, 2026-12-08. No implementado. Modalidad B.
03.3 ya implementa planes `expected_income` versionados; no su cobro.
Fuentes: [dominio §5](domain.md), [MVP-03](budget-liquidity.md),
[billetera](patrimonial-wallet.md) y [hoja de ruta](../IMPLEMENTATION_ROADMAP.md).
El algoritmo de dominio §5 sigue provisional; no programarlo como aprobado.

## Objetivo y límites

Separar expectativa, cobro real y asignación de propósito. Solo el cobro crea
ingreso físico. La distribución es propuesta y requiere confirmación manual;
asignar no crea patrimonio (I1–I4, I6–I7, I9). Sin distribución automática,
cotizaciones, transferencias bancarias ni reglas entre monedas.

## Entregas y estados

- **04.1 · Cobro:** seleccionar esperado de MVP-03, cuenta, importe y fecha
  efectiva; registrar un ingreso una sola vez y vincularlo al esperado.
  Expectativa cancelada no se cobra como pendiente. Manejo parcial y cobros
  extraordinarios requieren la decisión indicada abajo.
- **04.2 · Reglas y preview:** configurar reglas a fondos de igual moneda;
  cambiar una regla crea versión con vigencia. Calcular propuesta según fecha
  efectiva del ingreso y mostrar base, orden, redondeo, asignaciones y remanente.
  Generar/consultar preview no escribe aportes.
- **04.3 · Confirmación:** revalidar ingreso, reglas, destinos y disponibilidad
  dentro de transacción; guardar reparto, versiones/snapshot y operaciones
  virtuales atómicamente. Cambios que alteran la propuesta requieren presentarla
  otra vez y nueva confirmación, no aceptar silenciosamente otro resultado.
  Reintentar confirmación exitosa devuelve el reparto original.

## Decisiones que bloquean los contratos

| Tema | Alternativas y ejemplo discriminante |
|---|---|
| Parciales y extraordinarios | 03.3 aprobó el modelo de parciales y cancelación del remanente sin borrar ejecución; los pagos de compromisos ya lo usan. Para cobrar esperado 100 → 40 → pendiente 60, concretar fecha del remanente, sobrecobro, cobro no esperado y vinculación de ingreso existente en 04.1. No implementar cobro por inferencia desde 03.3. |
| Base porcentual | De 100, fijo 20 y dos reglas del 50 %: base común del remanente = 20/40/40; base sucesiva = 20/40/20 y 20 sin asignar. Elegir una, no mezclar interpretaciones. |
| Prioridad e insuficiencia | Orden entre fijos/porcentajes, empates, suma de porcentajes superior al 100 %, fijo parcialmente financiado o rechazo. El esquema previo no decide estas políticas. |
| Vigencia | Inclusividad de extremos, versiones retroactivas, reglas coincidentes y cómo mostrar propuesta histórica frente a reparto ya ejecutado. Lo ejecutado nunca se recalcula. |
| Disponibilidad y fecha | Ingreso ya gastado/asignado, fecha del aporte y cierres mensuales/diarios: no asumir que todo el importe cobrado sigue libre. Definir límites de reparto y eventual redistribución sin permitir duplicar aportes. |
| Corrección | Reversa de ingreso repartido y liberación de aportes: coordinar con Tracker y su validación de cierres; no borrar reparto ni ocultar insuficiencia. |

## Aceptación propuesta

U = dominio; I = SQLite/API; E = navegador; M = owner. No ejecutadas aún.

| ID / invariantes | Resultado exigido | Verificación prevista |
|---|---|---|
| ID-01 · I3/I4 | Esperado no afecta saldo. Cobro confirmado crea un ingreso y vínculo; timeout/retry o concurrencia no crean otro. Parciales conservan restante exacto si se aprueban. | U/I/E/M: 04.1 |
| ID-02 · I1/I6 | Preview no cambia saldos. El ejemplo 100/20/50 %/50 % coincide exactamente con la base elegida y muestra remanente. | U/I/E/M: 04.2 |
| ID-03 · I1 | Redondear porcentajes hacia abajo a unidad menor y dejar resto sin asignar; probar importes pequeños y límites int64, sin overflow en multiplicación intermedia. | U/I: 04.2 |
| ID-04 · I7 · AC10 | Cambiar 30 % a 40 % para nueva vigencia no modifica aportes anteriores; ambas versiones y líneas ejecutadas son consultables. | U/I/E/M |
| ID-05 · I2/I4/I6 | Confirmar crea un solo reparto y aportes; patrimonio físico intacto. Fallo intermedio revierte todo. Retry tras reinicio devuelve IDs originales. | I/E/M: 04.3 |
| ID-06 · I2/I7 | Regla/destino/disponibilidad cambia después de preview: rechazo recuperable y propuesta actualizada, sin aportes parciales ni confirmación automática. | I/E/M: 04.3 |
| ID-07 · I1/I4 | Moneda incompatible, vigencia inválida, key reutilizada con otro payload o reparto duplicado: error sin nuevos aportes. Confirmaciones concurrentes no duplican. | U/I/E |

## Contrato y persistencia

Superficies propuestas: cobros sobre esperados, consulta de reglas/versiones,
preview y confirmación idempotente. Definir rutas, payload normalizado y errores
por tramo antes de código. El token/snapshot de preview debe permitir comprobar
que se confirma el mismo resultado sin confundirse con la clave de retry.

Reutilizar `RecordMovement` / `recordMovementTx`, `recordOnce` y operaciones
virtuales; ningún segundo ledger de ingresos. Evolucionar `plans`,
`plan_versions` y sus vínculos de 03.3 mediante nuevas migraciones. La tabla
legacy `expected_incomes` se conserva pero no es el objeto expuesto actualmente;
su vínculo único no representa varios cobros.
Revisar la unicidad por ingreso de `distributions` al acordar reparto parcial.
No elegir política de producto por conveniencia del esquema.

Endurecer `money.PercentFloor` para el rango admitido antes de exponerlo;
el redondeo hacia cero documentado por el helper no define política para
operandos negativos. Reglas y base admitidas deben ser explícitas.

## Validación y aprendizaje

Manual previsto: esperado → cobro → preview sin cambios de patrimonio virtual
→ confirmar → consultar aportes/versiones → cambiar regla → comprobar histórico.
Completar resultados según decisiones; no es una función disponible hoy.
Automatizar respuesta perdida, reinicio, stale preview, rollback y browser
compilado/Vite × IP/localhost antes del handoff. Aprendizaje: seguir por separado
el ingreso físico y la asignación virtual; diagnosticar con fecha de cobro,
versión aplicada, base porcentual y cierres, no solo con la regla actual.
