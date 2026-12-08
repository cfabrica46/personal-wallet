# MVP-02 · Cuentas virtuales

Dos vistas por moneda: la física indica dónde está el dinero y la virtual su
destino. Patrimonio = suma de saldos físicos. Sin asignar = patrimonio menos
los saldos virtuales, incluido Sobrante. Nunca sumar las dos vistas.

| Caso | Resultado exigido |
|---|---|
| PW-01 | Dos cuentas físicas PEN de 300 y 700, aporte de 350 a Estudios: patrimonio 1.000, Estudios 350, sin asignar 650. No se elige banco para aportar. |
| PW-02 | Rechazar aportes por encima del disponible global, cruces de moneda y saldos físicos o virtuales insuficientes; nada parcial. |
| PW-03 | Mover 40 de Estudios a otro propósito: Estudios 310, destino +40, sin asignar y patrimonio intactos. Liberar devuelve dinero a sin asignar. |
| PW-04 | Reintentar el mismo envío recupera el resultado original incluso tras reiniciar. Misma clave con otro contenido: conflicto. |
| PW-05 | Viajes 300 USD, banco B 500 USD: pagar 200 desde B deja 100 en Viajes y 300 en B. Un solo gasto real. |
| PW-06 | Apartar 200 PEN para Comida, gastar 150: al iniciar el ciclo siguiente Comida empieza en cero y Sobrante recibe 50. No es ingreso. Solo una orden explícita reasigna ese dinero, a Comida o a otro destino. El calendario legacy se conserva antes de la primera apertura manual. |
| PW-07 | Ahorro continuo sin meta, o con objetivo e hitos opcionales. Mostrar saldo reservado y distancia al objetivo; los hitos no crean activos. |

**Actualización aprobada MVP-03.2:** el ciclo es manual, no el mes calendario;
ingresar dinero no lo inicia. Abrir otro ciclo cierra el anterior y lleva el
restante de fondos de gasto a Sobrante, sin afectar ahorros. La primera apertura
preserva saldos y cierres históricos. Sobrante es una cuenta
virtual persistente por moneda, distinta de sin asignar. La asignación del ciclo
no es un límite de presupuesto (MVP-03) ni se repone automáticamente.
Los aportes desde sin asignar se distinguen de reasignaciones, gastos y cierres.
La historia anterior de reservas vinculadas a bancos se conserva como evidencia
de origen, sin condicionar el próximo gasto.

### Fechas e historial

La regla siguiente es **legacy, solo hasta la primera apertura de ciclo**:
los cierres mensuales se muestran al **primer día del mes siguiente**, antes de
las operaciones de ese día. Son cálculos sobre hechos inmutables, no gastos ni
ingresos nuevos. Registrar un gasto de enero en febrero recalcula el remanente
de enero. Si la reducción deja descubierto un uso posterior de Sobrante, se
rechaza el gasto completo con la fecha del cierre insuficiente; no se sobrescribe
ni descuenta dos veces una reserva. Esta es la aplicación de la regla de cierres
diarios y operaciones retroactivas de [dominio §4b](domain.md).

Tras activar ciclos, el cierre es una transferencia virtual ejecutada e
inmutable al abrir el siguiente. No se recalcula su importe por gastos/aportes
retroactivos; si dejan descubierto ese cierre se rechazan. Los gastos ya
registrados conservan su ciclo, incluso cuando otro se abre el mismo día.
Semana/fin de semana y mes calendario no disparan cierres de fondos.
Detalle en [03.2](budget-liquidity.md).

### Contrato y límites

- `GET /api/wallet/PEN` o `/USD`: patrimonio, sin asignar, saldos virtuales,
  meta/hito y actividad. Importes en unidades menores como cadenas exactas.
- `POST /api/funds`: nombre, moneda, `saving|monthly`, grupo y meta/hito
  opcionales. El grupo puede compartirse, cambiarse o quitarse con
  `POST /api/fund-group`; reclasificar no genera aportes.
- `POST /api/allocations`: origen, destino, moneda, importe y fecha; un extremo
  vacío representa sin asignar. Devuelve el ID de la operación.
- `POST /api/accounts/{id}/events`: `fund_id` opcional solo para gastos.
  Mismas transacciones y claves de reintento que el Tracker.
- Archivo de un grupo con miembros y archivo/restauración de cuentas virtuales
  requieren política de ciclo de vida acordada; no hay acción de archivo en la UI.
