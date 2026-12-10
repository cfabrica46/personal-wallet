# Personal Wallet — Contexto maestro

**Versión:** 1.0 · **Fecha:** 2026-12-09  
**Estado:** antecedentes y necesidades del producto; propuestas pendientes de validación  
**Propósito:** fuente de verdad funcional para orientar, revisar y contrastar el desarrollo de Personal Wallet.

> Este documento describe qué necesita resolver el producto y por qué. No es una especificación técnica, un backlog comprometido, una definición de MVP ni una decisión de arquitectura. Los importes y las reglas documentadas son referencias del sistema personal al momento del análisis, no constantes que deban quedar incorporadas en el código.

## 1. Visión del producto

Personal Wallet nace de una necesidad real: administrar el dinero personal de manera confiable, rápida y comprensible cuando los ingresos se reciben en dólares, gran parte de los gastos ocurre en soles y el patrimonio se organiza en fondos con diferentes finalidades.

Actualmente la gestión está fragmentada entre un Excel de planificación financiera, un Google Sheet de historial patrimonial, una aplicación móvil de gastos, las cuentas bancarias y cálculos manuales. Cada herramienta resuelve una parte del problema, pero el propietario tiene que actuar como integrador de todo el sistema.

El producto busca reducir ese trabajo de integración, especialmente en el cambio de mes, las conversiones de moneda, los viajes y el registro cotidiano de consumos. Debe permitir responder qué dinero existe, dónde está, para qué está reservado, qué se ha gastado y cuánto queda realmente disponible, sin tener que reconstruir el estado cada vez.

### 1.1 Alcance y público

- Uso personal como finalidad inicial y criterio principal de éxito.
- Aplicación web como primera plataforma; acceso cómodo desde computadora y teléfono.
- Posibilidad futura de una experiencia específica para iPhone/iOS. No se decide si será web instalada, nativa, híbrida u otra solución.
- Eventual publicación para otros usuarios como posibilidad, no compromiso ni requisito para la primera versión. Podría descartarse.
- No se establece lenguaje, framework, base de datos, arquitectura, proveedor cloud, modelo de IA ni estrategia de integración bancaria.

### 1.2 Convenciones de lectura

- **Observado:** aparece en una fuente revisada.
- **Declarado:** comportamiento o necesidad descrita por el propietario.
- **Necesidad (N-xx):** resultado funcional que debe tenerse en cuenta en el desarrollo; no implica una pantalla ni una implementación específica.
- **Propuesta (P-xx):** alternativa o feature a explorar, aún no aprobada.
- **Decisión abierta (D-xx):** pregunta pendiente que no debe resolverse mediante una suposición silenciosa.

## 2. Fuentes y modelo actual

| Fuente | Función | Límites de la evidencia |
|---|---|---|
| `FINANZAS (2).xlsx` | Planificación mensual, ingresos, presupuesto PEN, gastos fijos, sobres, reglas, fondos anteriores y simulaciones. | Contiene fórmulas, valores de referencia y datos de distintas etapas; no representa un extracto bancario. |
| [Historial — Google Sheets](https://docs.google.com/spreadsheets/d/1zw_P8FEcjAKnMxxgPwUmwYgpLtGRQmLN9_1rHK4prHI) | Catálogo de fondos, fotos mensuales del patrimonio USD y resumen del último mes. | Se analizó la copia disponible en las fuentes; no se verificó en vivo. Último registro: noviembre de 2026. |
| Aplicación móvil de finanzas | Registro cotidiano de gastos y seguimiento práctico. | No se inspeccionó su base de datos, exportación ni funcionamiento; su uso se conoce por el relato del propietario. |
| Relato del propietario, 2026-12-09 | Cuentas, conversiones, sobres, cajas, dificultades, viajes y objetivos del producto. | Describe prácticas reales y ejemplos; no constituye un inventario de transacciones ni saldos bancarios. |

Para el patrimonio USD se toma Historial como la referencia más reciente entre los archivos examinados. Para el presupuesto PEN y sus reglas se toma Finanzas. Para el comportamiento cotidiano se toma el relato. Las divergencias no se corrigen ni fusionan automáticamente: deben explicarse y validarse. Ninguna de estas fuentes prueba por sí sola el saldo bancario actual.

## 3. Gestión mensual de ingresos y soles (PEN)

### 3.1 Cuentas y medios de pago

El propietario declara tres cuentas BBVA: dos en USD y una en PEN. También utiliza tarjeta de crédito y tarjeta de débito. Los ingresos llegan en USD; las necesidades operativas en PEN se atienden mediante conversiones. Puede existir efectivo durante viajes u otras circunstancias.

La cuenta indica dónde se encuentra el dinero; el sobre, caja o fondo indica para qué se ha destinado. Una tarjeta de débito es un medio de acceso al dinero de una cuenta, mientras que una tarjeta de crédito puede originar una obligación de pago. No se ha confirmado cómo están vinculados exactamente los fondos con cada cuenta, qué monedas factura la tarjeta de crédito ni cómo se registran sus pagos en la aplicación móvil.

### 3.2 Presupuesto de referencia

Datos de `00_RESUMEN`, `01_SOBRES`, `02_FIJOS` y `03_FONDOS` del Excel:

| Concepto | Importe |
|---|---:|
| Ingreso mensual de referencia | USD 2,500 |
| Tipo de cambio operativo de planificación | S/ 3.30 por USD |
| Equivalente teórico del ingreso | S/ 8,250 |
| Ahorro mensual objetivo | USD 1,050 (42%) |
| Presupuesto de vida mensual | USD 1,450 (58%) |
| Gastos fijos | S/ 2,765 |
| Presupuesto variable | S/ 2,020 |
| Total operativo calculado | S/ 4,785 |
| Caja chica mínima de referencia | S/ 700 |

Identidad de planificación: USD 2,500 = USD 1,050 de ahorro objetivo + USD 1,450 para vida mensual. Al tipo de cambio operativo, USD 1,450 × 3.30 = S/ 4,785 = S/ 2,765 + S/ 2,020. Esto **no significa** que todos los meses deban convertirse exactamente USD 1,450: el saldo previo, el cambio real, los pagos pendientes, los anticipos y los cambios de presupuesto pueden modificar la necesidad efectiva.

La cifra S/ 700 es un umbral de liquidez, no necesariamente un sobre adicional que deba sumarse al presupuesto. Su relación con los importes comprometidos o libres requiere aclaración (D-04).

### 3.3 Gastos fijos mensuales

`02_FIJOS!A2:D21`:

| Concepto | PEN/mes | Clasificación en la fuente |
|---|---:|---|
| Luz | 200 | Esencial |
| Agua | 50 | Esencial |
| Celular mamá | 90 | Esencial |
| Celular propio | 90 | Esencial |
| Smart Fit | 120 | Esencial |
| Seguro de salud | 220 | Esencial |
| Google One | 40 | Esencial |
| Netflix | 50 | Prescindible |
| Internet | 160 | Esencial |
| ChatGPT | 80 | Esencial |
| Crunchy | 20 | Prescindible |
| Spotify | 25 | Prescindible |
| Impuestos | 800 | Sin clasificación |
| Bubble | 20 | Sin clasificación |
| Universidad | 800 | Sin clasificación |
| **Total** | **2,765** | |

Los importes son presupuestos, no evidencia de pago. Pueden cambiar, desaparecer o aparecer nuevos conceptos. La fuente no define todos los vencimientos ni el estado pagado/pendiente de cada obligación. En particular, los impuestos pueden tener un importe real distinto al estimado.

### 3.4 Sobres de gastos variables

`01_SOBRES!A2:F10` distingue usos y exclusiones. Un sobre distribuye capacidad de gasto dentro del presupuesto mensual.

| Sobre | PEN/mes | Finalidad y restricciones observadas |
|---|---:|---|
| Comida | 200 | Alimentación habitual, supermercado, bebidas y delivery normal; celebraciones en Salidas. Exceso: Buffer o reducción de Salidas, no Regalos. |
| Transporte | 300 | Pasajes, taxi, combustible, peajes y estacionamiento. Revisable si aumenta el uso del auto. |
| Salidas / ocio | 770 | Restaurantes, citas, reuniones, cine, cafés y ocio; se congela por debajo del umbral de caja chica. |
| Vida diaria | 750 | Compras cotidianas y pequeños antojos; se sugiere esperar 24 h en compras superiores a S/ 150. |
| Regalos | Sin importe definido | Detalles para pareja/familia; no usar para cubrir otros sobres. |
| Salud | Sin importe definido | Gastos menores de salud; los grandes pueden requerir otro fondo. |
| Buffer | Sin importe definido | Imprevistos pequeños y ajustes; registrar motivo y revisar si se agota reiteradamente. |
| **Total asignado** | **2,020** | **Remanente de asignación en el plan: S/ 0.** |

Los importes vacíos no demuestran que no se pueda gastar en esas categorías; solo indican que no tienen asignación mensual explícita en esa versión. El propietario también separa combustible, alimentación, regalos, salidas u otros importes según el momento. Es necesario distinguir el presupuesto de referencia de la distribución efectivamente realizada cada mes.

### 3.5 Flujo operativo declarado

1. Se recibe el ingreso en USD.
2. Se revisa cuánto dinero quedó en PEN y qué obligaciones o gastos ya existen.
3. Se decide cuánto convertir a PEN y cuánto mantener en USD para ahorro u otros propósitos.
4. Se separa el dinero destinado a gastos fijos, alimentación, combustible y otros compromisos.
5. Se reparte el resto en sobres o se reserva en cajas según necesidades concretas.
6. Se gasta con cuentas, tarjetas o efectivo; se registran movimientos en la aplicación móvil.
7. Se verifica periódicamente el saldo disponible, y se hacen ajustes manuales cuando el plan no coincide con la realidad.
8. Al iniciar un nuevo ciclo se vuelve a calcular y conciliar lo anterior.

No siempre se cumple el orden anterior: puede haber gastos anticipados, conversiones adicionales, pagos realizados antes del cobro o ingresos que no llegan al inicio del mes calendario. Precisamente esas excepciones son parte central del problema.

## 4. Patrimonio y fondos en USD

### 4.1 Estructura de Historial

- `Catalogo!A1:H10`: nueve fondos activos con identificador, nombre, categoría, tipo, institución, aporte objetivo, regla y estado.
- `Historial!A1:G58`: 57 registros de saldos por fondo y mes, con aporte objetivo, comentario e institución. Son fotografías de estado, no un diario completo de movimientos.
- `Actual!A1:B6`: último mes, patrimonio registrado, cash disponible, inversión y aporte mensual objetivo.

### 4.2 Evolución observada

| Mes 2026 | Saldo total USD | Variación frente al registro anterior |
|---|---:|---:|
| Junio | 43,000 | — |
| Julio | 43,980 | +980 |
| Agosto | 42,850 | −1,130 |
| Septiembre | 43,900 | +1,050 |
| Octubre | 44,850 | +950 |
| Noviembre | 45,900 | +1,050 |

El aumento neto entre junio y noviembre es USD 2,900. El objetivo mensual suma USD 1,050 en las seis fotografías, pero la variación real del saldo no siempre coincide con ese objetivo. No es posible atribuir toda diferencia a aportes, consumos o rendimientos sin movimientos detallados. Los meses faltantes no deben inventarse.

### 4.3 Última fotografía disponible: noviembre de 2026

`Historial!A50:G58`; importes comprobados contra `Actual!B3:B6`.

| Fondo registrado | Tipo del mes | Saldo USD | Aporte objetivo USD |
|---|---|---:|---:|
| Botón rojo 3 meses | Inversión | 4,700 | 50 |
| Hikari | Cash disponible | 1,670 | 170 |
| Viajes Personales | Cash disponible | 6,780 | 380 |
| Buffer Líquido | Cash disponible | 1,500 | 0 |
| Seguridad Productiva | Inversión | 8,450 | 100 |
| Salud Patrimonial | Inversión | 8,350 | 200 |
| Viaje Familiar crecimiento | Cash disponible | 5,200 | 0 |
| Crecimiento Patrimonial Libre | Inversión | 8,850 | 150 |
| Crecimiento Personal/Trabajo | Cash disponible | 400 | 0 |
| **Total** | | **45,900** | **1,050** |

Desglose según las etiquetas de la fotografía: USD 15,550 cash disponible y USD 30,350 inversión. Estas etiquetas no demuestran que se hayan realizado inversiones reales ni identifican instrumentos financieros. Tampoco equivalen necesariamente a disponibilidad para consumo libre: parte del cash tiene destinos protegidos.

### 4.4 Evolución del modelo y reglas

El Excel contiene un esquema anterior o paralelo (`03_FONDOS`) de Ahorro Base y Emergencia Operativa (objetivo USD 2,000), y fondos pasados para iPhone y Colombia. Las hojas `Simulacion` y `Simulacion POST` proyectan escenarios con esos fondos; no son saldos efectivos. Historial contiene una organización patrimonial más granular. No se deben sumar ambos modelos como si fueran patrimonios independientes.

El catálogo también difiere de la última fotografía: por ejemplo, Hikari figura con objetivo USD 350 en el catálogo y USD 170 en noviembre; el fondo de viajes usa un nombre diferente; Botón rojo figura como cash disponible en catálogo e inversión en noviembre. Los fondos pueden cambiar de nombre, tipo, aporte, finalidad o estado. No debe reescribirse la historia al modificar su configuración vigente. La correspondencia entre nombres e identificadores debe confirmarse.

El Excel documenta un piso patrimonial de USD 40,000 como último recurso, restricciones de emergencia, uso exclusivo de metas, congelación del ocio cuando PEN baja de S/ 700, alerta `USD_FUGA` si la tarjeta usa USD por insuficiencia de PEN, espera de 48 h para caprichos superiores a S/ 800 y un «impuesto al gusto» del 10% destinado a emergencia. También contempla el seguimiento de días bajo el mínimo, uso del Buffer y aporte neto a fondos (`05_CONTROL_MENSUAL`). Son políticas observadas que pueden evolucionar; no se asume que todas sigan vigentes o que deban automatizarse tal cual. La denominación «inversión» no es una recomendación financiera.

## 5. Hallazgos de calidad y límites de las fuentes

| ID | Hallazgo | Consecuencia |
|---|---|---|
| H-01 | `00_RESUMEN!B14` muestra S/ 2,040 porque el nombre definido `FIJOS_PEN` apunta a `02_FIJOS!C16` (Bubble, S/ 20) en vez del total `C21` (S/ 2,765). | El total operativo correcto según las partidas es S/ 4,785; el valor mostrado subestima S/ 2,745. No migrar ese resultado como válido. |
| H-02 | `03_FONDOS!D4` es USD 1,050, pero `05_CONTROL_MENSUAL!E1` conserva una referencia de +1500. | Puede ser una meta antigua; se necesita una sola meta vigente por periodo y conservar la histórica. |
| H-03 | Los fondos del Excel y los de Historial no coinciden; el catálogo y las fotos mensuales también difieren. | No asumir equivalencia exacta ni duplicar el patrimonio al importar. |
| H-04 | Historial registra incluso una línea de efectivo de Colombia (julio) con BBVA en la columna Banco. | La ubicación física/bancaria y la finalidad del dinero requieren distinguirse. |
| H-05 | Regalos, Salud y Buffer no tienen importe explícito; el control mensual está escasamente poblado. | Ausencia de datos no equivale a cero real ni permite reconstruir ejecución pasada. |
| H-06 | El último cierre registrado es noviembre; no hay datos de diciembre en esa copia. | USD 45,900 es un último saldo histórico, no un saldo confirmado al 9 de diciembre. |

No se modificaron los archivos originales. Los cálculos anteriores se comprobaron sobre los importes y fórmulas almacenados en las copias disponibles. No se realizó conciliación con BBVA ni con la aplicación móvil.

## 6. Problemas principales y necesidades funcionales

Los identificadores de esta sección permiten comprobar posteriormente si una feature resuelve una necesidad auténtica. Las propuestas de la sección 7 no son la única forma de resolverla.

### N-01 · Visibilidad del dinero real y del dinero disponible

**Situación:** los saldos de banco, las asignaciones y los consumos están repartidos entre herramientas. Un saldo alto en PEN no implica que todo pueda gastarse, porque incluye fijos, sobres o cajas. En USD ocurre algo similar con fondos protegidos.

**Resultado necesario:** distinguir saldo por cuenta/moneda, dinero reservado, dinero libre, obligaciones pendientes y, cuando corresponda, deuda. Poder explicar de dónde surge cada cifra, evitando contar dos veces dinero que ya está dentro de una cuenta.

**Comprobación:** al reservar S/ 500 para una finalidad, la cuenta no pierde S/ 500 por ese solo hecho; el importe libre sí disminuye. Un pago real debe modificar el saldo y su reserva según corresponda.

### N-02 · Distribución del ingreso y gastos fijos

**Situación:** el ingreso llega en USD y el propietario debe convertir una parte, asignar dinero a obligaciones fijas y organizar el resto del mes. Los importes reales pueden diferir de los planificados.

**Resultado necesario:** conocer la planificación de cada ciclo, obligaciones pendientes y pagadas, distribución de ingresos y conversiones necesarias sin rehacer todos los cálculos. Distinguir presupuesto previsto, reserva disponible y gasto ejecutado.

**Comprobación:** si un servicio se pagó antes del nuevo cobro, no debe cobrarse ni reservarse por segunda vez por error. Cambiar su importe para un mes futuro no modifica los pagos históricos.

### N-03 · Transición mensual y arrastre de saldos

**Situación:** el inicio de un nuevo ciclo es uno de los momentos de mayor fricción. Puede quedar dinero sobrante, faltar dinero o haberse utilizado USD para anticipar gastos del siguiente periodo. Hoy se requieren sumas, restas y verificaciones repetidas para entender cuánto convertir y cómo reasignar.

**Resultado necesario:** reconstruir el punto de partida del nuevo ciclo, reconocer pagos/anticipos ya realizados, conservar reservas que siguen vigentes y reflejar diferencias sin duplicar movimientos. No confundir la fecha del gasto con la del ingreso ni con la del periodo al cual se atribuye.

**Escenarios de comprobación, ilustrativos (no saldos actuales):**

- Sobrante: quedan S/ 400 libres al cerrar un ciclo; para un nuevo plan de S/ 4,785, la necesidad adicional sería S/ 4,385 si esos S/ 400 se reutilizan íntegramente y no hay otras obligaciones o reservas. Si no se reutilizan, el cálculo cambia.
- Sobrante protegido: si de los S/ 400, S/ 300 pertenecen a una caja, solo S/ 100 son libres bajo esa restricción; la caja no se debe consumir automáticamente.
- Anticipo: antes del salario se convirtieron USD 200, se recibieron S/ 660 y se pagaron S/ 500 de gastos del siguiente ciclo. Si esos gastos forman parte del plan de S/ 4,785 y los S/ 160 restantes siguen libres, la necesidad adicional de PEN es S/ 4,125, bajo esas hipótesis. La conversión original y los gastos deben conservarse; no registrar otros S/ 500 de gasto al iniciar el mes. Los USD 200 ya salidos deben seguir visibles en el patrimonio y su financiación no se debe asumir resuelta.
- Pago pendiente: una compra del mes anterior permanece en la tarjeta de crédito. No debe confundirse con dinero libre ni registrarse como un gasto nuevo al pagar la tarjeta, si ya se reconoció el consumo.

La política exacta de arrastre, financiación anticipada y cierre permanece abierta.

### N-04 · Sobres y control de consumo

**Situación:** el propietario asigna dinero a categorías operativas y lo reajusta cuando aparece un gasto no previsto. El Excel describe restricciones, pero la ejecución sucede en otro lugar.

**Resultado necesario:** saber cuánto se asignó, consumió y queda por finalidad y periodo; identificar excesos y redistribuciones; distinguir límites de gasto de reservas efectivas. Mantener flexibilidad para sobres sin asignación, nuevas categorías y cambios temporales.

**Comprobación:** mover dinero de Salidas a Transporte no cambia por sí mismo el saldo bancario ni constituye un gasto. Una compra clasificada en Transporte debe afectar una sola vez el consumo correspondiente.

### N-05 · Registro cotidiano de baja fricción

**Situación:** tras una salida pueden existir compras de ropa, comida, postre, taxi y combustible por S/ 300–400. Registrarlas individualmente consume tiempo; a menudo se ingresa únicamente el total o la diferencia entre dos saldos. Si el registro se posterga al día siguiente, se mezclan fechas y finalidades. Se pierde detalle, aunque se conserva una aproximación del gasto agregado.

**Resultado necesario:** registrar movimientos con poco esfuerzo, con el nivel de detalle que sea posible en el momento; permitir completar, corregir o clasificar posteriormente sin crear gasto duplicado. Representar explícitamente cuando se desconoce el desglose y no inventar categorías o fechas.

**Comprobación:** registrar primero S/ 400 globales y después desglosar S/ 100 de transporte, S/ 120 de comida y S/ 180 de ropa debe mantener el gasto total en S/ 400. Una gaseosa del día siguiente debe poder separarse si se identifica después.

### N-06 · Conciliación y corrección de diferencias

**Situación:** los datos registrados, el saldo de las cuentas y el efectivo pueden no coincidir por olvidos, operaciones en tránsito, errores, comisiones o gastos agrupados.

**Resultado necesario:** detectar y explicar diferencias, corregir o registrar ajustes con trazabilidad; no tratar automáticamente toda discrepancia como consumo ni ocultarla sobrescribiendo el saldo. Poder retomar el sistema aun cuando el historial sea incompleto.

**Comprobación:** si el saldo registrado es S/ 900 y el banco muestra S/ 850, la diferencia de S/ 50 debe poder revisarse. Si se trata de una compra ya anotada, no duplicarla; si se desconoce el origen, mantenerlo como diferencia pendiente o ajuste identificado, según política futura.

### N-07 · Viajes y gestión multimoneda

**Situación:** durante un viaje conviven gastos del destino, efectivo, compras con tarjetas USD o en moneda local, conversiones y obligaciones domésticas en PEN. Al regresar puede quedar dinero en otra moneda y existen consumos aún pendientes de liquidación. El propietario necesita reconstruir el estado de todo el dinero.

**Resultado necesario:** conservar los importes y monedas originales, distinguir conversiones de consumos, conocer fondos de viaje y obligaciones domésticas simultáneamente, y representar sobrantes en moneda extranjera sin asumir que se convirtieron. Un importe equivalente debe identificarse como tal, con su tipo de cambio cuando aplique.

**Comprobación:** cambiar USD por EUR mueve valor entre monedas (y puede implicar una comisión); no equivale a gastar todo el USD cambiado. Una compra en EUR reduce la tenencia correspondiente o genera una obligación de tarjeta. Al volver, los EUR no gastados siguen existiendo. La luz e internet de casa continúan siendo obligaciones independientes del viaje.

### N-08 · Fondos patrimoniales y evolución de ahorros

**Situación:** Historial captura saldos mensuales de fondos USD, aportes objetivo y comentarios; no permite explicar siempre cada variación ni seguir fácilmente cambios de estructura.

**Resultado necesario:** conocer patrimonio por fondo y moneda, aportes previstos y reales cuando estén disponibles, saldos históricos, retiros, reasignaciones y finalidad de los fondos. Conservar cierres antiguos y distinguir variación del saldo de ahorro aportado. No contabilizar dos veces fondos y cuentas que representan el mismo dinero.

**Comprobación:** transferir USD 200 entre dos fondos internos no aumenta el patrimonio total. Un objetivo de aporte no debe presentarse como aporte ejecutado sin evidencia. La ausencia de un fondo en un mes no demuestra necesariamente que su saldo sea cero o que se haya cerrado.

### N-09 · Tarjetas y obligaciones de pago

**Situación:** se utilizan tarjetas de crédito y débito; los medios de pago pueden afectar distintas cuentas o monedas. Los viajes y cambios de mes complican la identificación de cargos pendientes.

**Resultado necesario:** distinguir consumo, deuda, pago de deuda y débito de cuenta. Mostrar las obligaciones relevantes para decidir cuánto dinero está libre. Esta necesidad se deduce del uso declarado de tarjetas, no de una inspección de sus estados de cuenta.

**Comprobación:** una compra de S/ 100 con crédito seguida de un pago de S/ 100 a la tarjeta no debe mostrarse como S/ 200 de gasto. La deuda pendiente y el efectivo deben reflejar cada evento según su naturaleza.

## 7. Funcionalidades propuestas y posibilidades

### P-01 · Vista consolidada del estado financiero (N-01, N-08, N-09)

Explorar una vista que reúna cuentas, fondos, reservas, deuda, dinero libre y métricas del ciclo, con importes separados por moneda y un equivalente consolidado claramente identificado si se necesita. Puede haber distintos niveles de detalle: operativo PEN y patrimonial USD. No se prescribe un dashboard concreto.

### P-02 · Planificación de ingresos, obligaciones y conversión (N-02)

Explorar plantillas mensuales editables, compromisos con vencimiento, marcas de pago, distribución del salario y estimaciones de conversión. Mostrar diferencia entre tipo de cambio operativo y tipo de cambio realmente aplicado; permitir ingresos parciales, variables o retrasados.

### P-03 · Asistente de cambio de ciclo (N-03, N-06)

Explorar un proceso guiado, una vista de conciliación o un cálculo automático verificable que considere saldos libres, reservas persistentes, gastos anticipados, deuda y obligaciones del siguiente periodo. Mostrar los componentes de la cifra antes de confirmar cambios. Considerar distintos destinos del sobrante: arrastre, reserva, ahorro u otro decidido por el usuario.

### P-04 · Presupuestos y sobres flexibles (N-04)

Explorar asignación por periodo y moneda, redistribución, límites de categorías, reglas de protección y avisos de exceso. Posible subdivisión de gastos por semana o fin de semana si ayuda al control real; la granularidad no está decidida.

### P-05 · Captura rápida y clasificación posterior (N-05, N-06)

Explorar registro rápido de monto y moneda, desglose de un total, registro agrupado de varias compras, edición posterior y bandeja de movimientos pendientes de clasificar. Posibles mecanismos adicionales: texto libre, dictado, importación, lectura de recibos o sugerencias asistidas. Todos requieren evaluación de precisión, privacidad y esfuerzo; IA no es requisito. Comparar alternativas por tiempo y número de interacciones, no por cantidad de funcionalidades.

### P-06 · Cajas de ahorro operativo (feature adicional solicitada; N-01, N-04)

El propietario reserva parte de su dinero sobrante en PEN para una finalidad que no quiere consumir ahora. Ejemplo declarado: «Caja enero», a la que separa S/ 500 para la visita de su novia. No se ha confirmado si S/ 500 es un aporte recurrente ni cuál es el objetivo total.

Explorar cajas con nombre, finalidad, saldo reservado, aportes y retiros, objetivo y fecha opcionales. Una caja podría persistir entre meses, admitir aportes extraordinarios y liberar remanentes. Debe diferenciarse de un sobre mensual y de un fondo patrimonial de largo plazo, sin imponer que internamente sean entidades diferentes.

Ejemplo: S/ 1,000 libres antes de reservar; se destinan S/ 500 a Caja enero. El saldo de la cuenta permanece igual; quedan S/ 500 libres y S/ 500 reservados. Si luego se gastan S/ 100 de la caja, debe quedar S/ 400 reservado y reconocerse el gasto real una sola vez.

### P-07 · Gestión de viajes y operaciones multimoneda (N-07)

Explorar agrupación de movimientos por viaje, presupuesto del viaje, efectivo por moneda, conversiones, cargos internacionales, comisiones y conciliación de regreso. La agrupación por viaje no debe eliminar los movimientos de las cuentas ni duplicar el gasto en reportes globales. La moneda doméstica sigue siendo visible.

### P-08 · Historial de patrimonio y metas (N-08)

Explorar vistas de evolución mensual, metas y aportes de fondos, cambios de configuración, cierres, gráficos e importación de fotografías históricas. Considerar separación entre aportes, retiros, transferencias y cambios de valoración cuando exista información suficiente. No inventar transacciones para convertir una fotografía en un historial detallado.

### P-09 · Simulador financiero (feature adicional solicitada)

El propietario disfruta analizar escenarios hipotéticos, por ejemplo cuánto convertir si quedan S/ 300 para llegar a fin de mes, qué ocurre al aparecer un gasto inesperado o al cambiar el salario o tipo de cambio.

Explorar escenarios aislados del estado real: ingresos, gastos, fecha de próximo cobro, saldo disponible, obligaciones, cajas protegidas, ahorro objetivo, tipos de cambio y distribución por días. El resultado debe exponer hipótesis, mostrar el efecto sobre liquidez y patrimonio, y no crear movimientos reales por el solo hecho de simular. Ejemplo hipotético: si necesita S/ 800 en total y tiene S/ 300 libres, faltan S/ 500; a un cambio de 3.30 sin comisiones son aproximadamente USD 151.52. Con reservas, deudas o comisiones, el cálculo puede ser distinto. La aplicación no debe presentar un escenario como garantía.

### P-10 · Reglas personales, alertas y revisión de ejecución (N-04, N-08)

Explorar políticas configurables inspiradas en `04_REGLAS`: mínimos de liquidez, congelación de ocio, alertas de uso inesperado de USD, protecciones de fondos y hábitos de gasto. Diferenciar aviso, restricción de planificación y bloqueo de operación. Medir días por debajo del mínimo, consumo de Buffer y aportes netos si existen datos suficientes. Decidir cuáles reglas continúan siendo útiles antes de adoptarlas.

### P-11 · Conciliación e importación asistida (N-05, N-06, N-09)

Explorar carga de extractos o exportaciones, identificación de duplicados, comparación de saldos, tratamiento de movimientos pendientes y conciliación de tarjeta. La disponibilidad de integraciones BBVA o exportación de la app móvil no está confirmada. La conexión automática a cuentas no es requisito inicial.

### P-12 · Acceso móvil y eventual uso público

Explorar una experiencia web adaptable a pantalla pequeña y, posteriormente, iOS, con énfasis en registrar gastos fuera de casa. Si se decide abrir la aplicación a terceros, revisar separación de usuarios, privacidad, reglas personalizables, exportación y demás obligaciones aplicables. No se justifica implementar hoy una plataforma comercial únicamente por esa posibilidad.

## 8. Criterios transversales de coherencia

Estos criterios son interpretaciones propuestas a partir de los problemas; deben validarse al definir las reglas de dominio. No constituyen una arquitectura ni obligan a usar contabilidad de partida doble.

| Concepto | Distinción funcional a preservar |
|---|---|
| Saldo de cuenta | Dinero existente en una ubicación; moneda propia. |
| Ingreso / gasto | Entradas o consumos efectivos, distintos de una mera asignación. |
| Transferencia / conversión | Movimiento entre ubicaciones o monedas propias; comisiones y diferencias, si existen, deben poder distinguirse. |
| Reserva / asignación | Dinero destinado a un fin; por sí sola no modifica el saldo de una cuenta. |
| Sobre | Capacidad o reserva de gasto operativo para un periodo; comportamiento exacto por validar. |
| Caja | Reserva voluntaria para un objetivo personal, potencialmente entre periodos. |
| Fondo patrimonial | Bloque de ahorro o patrimonio, con finalidad y posibles reglas de uso. |
| Obligación / deuda | Importe pendiente; no necesariamente un nuevo gasto al pagarlo. |
| Presupuesto / simulación | Intención o hipótesis; no evidencia de ejecución. |
| Cierre / fotografía histórica | Estado registrado a una fecha, con limitaciones de detalle. |
| Conciliación | Comparación con una fuente de saldo externo y resolución trazable de diferencias. |

Además, se proponen como criterios de calidad: exactitud monetaria y redondeo explícito; identificación de moneda y fecha; capacidad de corrección sin perder explicación histórica; protección de datos financieros y acceso; copias de seguridad y exportación; portabilidad de datos; legibilidad de los cálculos; baja fricción en el registro móvil. No se fijan todavía métricas, formatos ni controles técnicos concretos.

## 9. Roadmap conceptual de exploración (no comprometido)

El orden propuesto parte del impacto de las dificultades descritas y de sus dependencias funcionales. No asigna fechas, sprints, entregables técnicos ni contenido definitivo de MVP. La captura rápida merece validación desde el comienzo, aunque su evolución pueda continuar en etapas posteriores.

| Horizonte propuesto | Objetivo de exploración | Necesidades / propuestas |
|---|---|---|
| A · Comprensión y base confiable | Validar términos, cuentas, saldos iniciales, fuentes de datos y tratamiento de movimientos, conversiones y obligaciones. Investigar cómo se registra un gasto con poca fricción. | N-01, N-05, N-06, N-09; P-01, P-05, P-11 |
| B · Operación mensual PEN | Reducir cálculos manuales de salario, fijos, sobres, consumos y conversión; entender la transición entre ciclos con casos reales. | N-02, N-03, N-04; P-02, P-03, P-04 |
| C · Patrimonio y reservas | Integrar la visión USD y su historial; explorar cajas persistentes, metas y reglas de protección. | N-08, N-01; P-06, P-08, P-10 |
| D · Contextos complejos | Validar viajes, varias monedas, tarjetas, operaciones pendientes y conciliación avanzada; probar casos cruzados con la operación mensual. | N-06, N-07, N-09; P-07, P-11 |
| E · Planeación y ampliación | Simulaciones aisladas, acceso iOS más integrado y eventual evaluación de producto público. | P-09, P-12 |

La base debe reconocer la existencia de varias monedas desde su análisis inicial; el horizonte D trata de la experiencia completa de viaje, no de posponer todo soporte de USD/PEN. Los horizontes pueden solaparse o reordenarse según los descubrimientos. El roadmap no sustituye las necesidades identificadas ni autoriza features adicionales por sí mismo.

## 10. Decisiones pendientes de dominio

| ID | Pregunta que debe resolverse antes de especificar el comportamiento correspondiente |
|---|---|
| D-01 | ¿El periodo presupuestario es el mes calendario, el ciclo de cobro u otro? ¿Cómo se tratan fechas efectivas y registros tardíos? |
| D-02 | ¿Qué destino tiene el dinero libre sobrante: arrastre, ahorro, caja o elección cada mes? ¿Qué sucede con sobres no consumidos? |
| D-03 | ¿Cómo se financia y recupera una conversión anticipada: se atribuye al nuevo ingreso, a un fondo USD u otra fuente? ¿Cómo se clasifica un gasto anticipado? |
| D-04 | ¿El mínimo S/ 700 se mide sobre saldo de cuenta PEN, efectivo total, dinero libre o una combinación? ¿Qué operaciones congela realmente? |
| D-05 | ¿Cuáles reglas y categorías del Excel siguen vigentes? ¿Qué significado tienen importes vacíos, impuestos variables y el aporte objetivo antiguo? |
| D-06 | ¿Qué cuentas contienen cada fondo? ¿«Inversión» representa un destino, una inversión ejecutada o ambos? ¿Qué fondos pueden reasignarse? |
| D-07 | ¿Cómo se reconcilian IDs del catálogo, nombres históricos y fondos del Excel? ¿Qué datos conviene migrar y desde qué fecha? |
| D-08 | ¿Qué diferencia exacta hay entre categoría de gasto, sobre y caja? ¿Puede una transacción consumir varios presupuestos? ¿Cuándo caducan las reservas? |
| D-09 | ¿Cómo se opera con tarjetas: moneda de facturación, cierre, vencimiento, cuotas, devoluciones, cargos pendientes y pago parcial? |
| D-10 | ¿Qué tipos de cambio se conservan para conversiones y compras internacionales? ¿Cómo se valora el patrimonio consolidado sin confundir valoración con flujo efectivo? |
| D-11 | ¿Qué nivel mínimo de detalle debe tener un registro rápido? ¿Cómo se desglosa posteriormente sin duplicarlo? ¿Qué fuentes de importación realmente existen? |
| D-12 | ¿Cómo se inicializan los saldos si el registro anterior está incompleto? ¿Cómo se aceptan y auditan diferencias? |
| D-13 | ¿Las cajas tienen fecha de caducidad, objetivo, recurrencia o prioridad? ¿Qué pasa con el saldo de Caja enero al finalizar su propósito? |
| D-14 | ¿Qué operaciones se permiten con fondos protegidos y quién decide una excepción? ¿Los avisos son informativos o se convierten en restricciones del plan? |
| D-15 | ¿Qué debe incluir la primera versión utilizable y qué queda para después? ¿Qué experiencia móvil se requiere inicialmente? |

## 11. Escenarios de validación del producto

Estos escenarios son referencias funcionales para futuras especificaciones y pruebas. Los resultados concretos dependen de las políticas aprobadas; no se deben tratar como requisitos de implementación detallados.

| Escenario | Necesidad que se verifica | Resultado esperado a nivel de producto |
|---|---|---|
| V-01. Cobro normal en USD y distribución PEN | N-01, N-02, N-04 | Se puede explicar la distribución y cuánto queda libre. |
| V-02. Nuevo ciclo con sobrante libre | N-03 | El sobrante se reconoce según la decisión de arrastre. |
| V-03. Nuevo ciclo con dinero reservado | N-01, N-03 | No se toma una reserva como dinero libre sin decisión explícita. |
| V-04. Conversión anticipada y gastos previos al cobro | N-02, N-03 | Se reconocen conversión y gastos existentes sin duplicarlos. |
| V-05. Compra agrupada y posterior desglose | N-05, N-06 | El total permanece correcto y mejora el detalle. |
| V-06. Gasto olvidado de otro día | N-05, N-06 | Se permite corregir la fecha o señalar incertidumbre sin falsificar la historia. |
| V-07. Viaje, consumo en EUR y obligaciones PEN | N-07, N-02 | Coexisten los flujos sin confundir monedas ni omitir gastos domésticos. |
| V-08. Retorno con efectivo extranjero | N-07, N-01 | El remanente permanece visible hasta que se use o convierta. |
| V-09. Aporte y retiro de Caja enero | N-01, N-04; P-06 | Se diferencia reservar, liberar y gastar dinero. |
| V-10. Traspaso entre fondos USD | N-08 | No aumenta artificialmente el patrimonio. |
| V-11. Compra con crédito y pago posterior | N-09 | El consumo no se duplica; deuda y saldo quedan explicados. |
| V-12. Diferencia con saldo bancario | N-06 | Es visible y corregible con evidencia o como ajuste identificado. |
| V-13. Simulación de falta de liquidez | P-09 | Se estiman alternativas sin modificar el estado real. |
| V-14. Cambio de nombre/aporte de fondo | N-08 | Los cierres previos siguen interpretables. |
| V-15. Consulta desde iPhone | P-12, N-05 | La operación relevante es practicable en móvil, según el alcance aprobado. |

## 12. Gobierno de esta fuente de verdad

Este archivo debe poder leerse antes de desarrollar el producto y consultarse en cualquier etapa para verificar qué problema se intenta solucionar. No pretende contener cada detalle técnico ni convertirse en un diario de progreso.

### 12.1 Uso recomendado durante el desarrollo

1. Antes de definir una feature, identificar la necesidad `N-xx` que resuelve o la propuesta `P-xx` que explora.
2. Si no existe correspondencia, clasificarla como una propuesta nueva, explicar su motivación y esperar una decisión de alcance antes de tratarla como compromiso. Las mejoras técnicas internas pueden justificarse por necesidades existentes sin convertirse por sí mismas en features de producto.
3. Antes de dar una necesidad por cubierta, comprobar escenarios `V-xx` relevantes y reconocer las limitaciones de la solución. Una pantalla disponible no demuestra que el problema esté resuelto.
4. Documentar las decisiones `D-xx` cuando se validen, con fecha, motivo e impacto. Mantener las especificaciones de implementación separadas de los antecedentes; enlazarlas cuando existan.
5. No actualizar cifras históricas por el solo hecho de que cambie el saldo. Las nuevas fotografías y reglas vigentes deben tener su fecha y fuente.
6. Si se decide descartar o posponer una necesidad o propuesta, conservar el registro y su justificación. No eliminar silenciosamente el antecedente.

### 12.2 Registro de cobertura sugerido

La siguiente estructura podría mantenerse en un archivo separado para evitar convertir el contexto maestro en un historial de ejecución creciente:

| ID de contexto | Feature / especificación vinculada | Estado | Evidencia / motivo |
|---|---|---|---|
| N-03 | Por definir | Sin especificar | Escenarios V-02, V-03 y V-04 |
| P-06 | Por definir | Propuesta | Caja enero; V-09 |
| P-09 | Por definir | Propuesta | Simulación de liquidez; V-13 |

Estados posibles: identificado, en análisis, aprobado, en desarrollo, cubierto, pospuesto, descartado. Son sugerencias de gobierno, no estados actuales de un repositorio. No se auditó ninguna implementación existente.

### 12.3 Control de cambios del contexto

| Versión | Fecha | Cambio |
|---|---|---|
| 1.0 | 2026-12-09 | Consolidación inicial de necesidades, fuentes financieras, hallazgos, propuestas y escenarios. |

---

**Criterio rector:** Personal Wallet tendrá valor si permite administrar dinero real y reservado con menos esfuerzo y más confianza, especialmente en los momentos que hoy exigen reconstruir manualmente la situación. La tecnología, el número de funcionalidades y la posibilidad de publicación deben estar al servicio de ese resultado, no reemplazarlo.
