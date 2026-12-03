# AI Engineering Playbook — Desarrollo colaborativo con agentes

**Versión:** 0.1 · **Fecha:** 2026-12-02 · **Estado:** experimental, sujeto a evolución

## 1. Propósito y origen

Este playbook nace de la experiencia construyendo un proyecto personal complejo mediante agentes de programación: una primera etapa de delegación autónoma produjo rápidamente arquitectura, código, pruebas y documentación, pero la velocidad de ejecución superó la capacidad del desarrollador de comprender y mantener la implementación.

Su objetivo es transferir los aprendizajes a cualquier proyecto de software, sin imponer el stack, arquitectura, metodología o herramientas de un proyecto anterior. Es una guía inicial para adaptar, no una fuente de verdad absoluta ni una orden de reestructurar un repositorio existente.

Buscamos simultáneamente:

- Software funcional, legible, seguro y verificable.
- Ownership técnico real del desarrollador: poder explicar, diagnosticar y modificar el sistema.
- Delegación eficiente con agentes, sin perder fundamentos de ingeniería.
- Continuidad entre modelos, sesiones y herramientas.
- Coste sostenible de tokens y de mantenimiento documental.

**Principio:** limitar el alcance funcional de un incremento, no la capacidad evolutiva de su arquitectura. Evitar tanto el prototipo desechable como la ingeniería especulativa.

## 2. Modalidades de colaboración

| Modalidad | Diseño | Implementación | Aplicación |
|---|---|---|---|
| A — Delegación autónoma | Agente, dentro de restricciones aprobadas | Agente | Trabajo mecánico, conocido o de bajo valor formativo. |
| B — Diseño colaborativo | Owner y agente | Principalmente agente | Predeterminada para funcionalidades relevantes. |
| C — Implementación guiada | Owner con asistencia | Principalmente owner | Aprendizaje profundo, tecnologías nuevas, reglas críticas o práctica deliberada. |

La modalidad se decide por tarea o incremento, no por proyecto completo. La delegación no elimina la responsabilidad de comprender las decisiones importantes. El agente no debe apropiarse de la parte reservada al owner en modalidad C.

## 3. Selector de metodología: C/U/R + objetivo de aprendizaje

Evaluar complejidad (C), incertidumbre (U) y riesgo (R) en escala 1–3. Registrar de manera breve el motivo cuando influya en el proceso.

| Factor | 1 — Bajo | 2 — Medio | 3 — Alto |
|---|---|---|---|
| C | Cambio localizado | Varias responsabilidades | Múltiples módulos o arquitectura |
| U | Solución y requisitos conocidos | Algunas alternativas o dudas | Problema o tecnología sin validar |
| R | Reversible, sin impacto sensible | Regresiones o consistencia moderada | Seguridad, pérdida de datos, dinero, exposición, cambios irreversibles |

Reglas de selección (pueden combinarse):

- Todo bajo: ejecución directa, criterios y comprobaciones proporcionales.
- Algún factor medio: task-driven development, alcance y criterios de aceptación breves.
- C3: lightweight SDD, plan y límites explícitos.
- U3: spike acotado con pregunta, presupuesto y criterio de salida; no confundir exploración con implementación definitiva.
- R3: spec mantenida, invariantes, pruebas relevantes y aprobación humana antes de acciones de riesgo, incluso durante un spike.
- TDD selectivo para invariantes, transiciones, errores reproducibles y regresiones. No exigirlo por ceremonia a todo cambio.
- Elegir A/B/C en paralelo al selector. Un cambio técnicamente sencillo puede ser C si interesa aprenderlo.

## 4. Workflow de una funcionalidad relevante

| Etapa | Responsabilidad / evidencia |
|---|---|
| 1. Contexto | Leer instrucciones, estado, spec y documentación pertinente; inspeccionar Git. Cargar skills necesarias, no todas. |
| 2. Discovery | Problema, alcance, exclusiones, criterios de aceptación. |
| 3. Diseño | En modalidad B/C, discutir antes de implementar: datos, entidades, flujos, contratos, módulos, alternativas, patrones, errores y pruebas. Pedir aprobación solo para decisiones materiales. |
| 4. Implementación | Incrementos pequeños, cambios coherentes, conservar trabajo existente. No expandir alcance sin autorización. |
| 5. Verificación automática | Pruebas, type checking, lint, build, análisis de seguridad u otras comprobaciones según impacto. Registrar comandos y resultados reales. |
| 6. Transferencia de conocimiento | Explicar cambios relevantes, recorrido vertical, decisiones, errores/correcciones y pruebas. |
| 7. Validación del owner | Proporcionar un procedimiento reproducible; el owner ejecuta o explora manualmente las operaciones importantes. |
| 8. Feedback | Registrar diferencias entre expectativas, implementación y necesidades nuevas; acordar correcciones o backlog. Revalidar cambios afectados. |
| 9. Cierre | Revisar diff, evaluar impacto documental, actualizar solo documentos afectados, registrar checkpoint y proponer commit. |
| 10. Aprobación | Owner aprueba el incremento y el commit según política Git. |

Los checkpoints de diseño, aprendizaje y aceptación manual son proporcionales. No bloquear cambios triviales con un proceso pesado. Si la validación manual está pendiente, decirlo y no presentar la funcionalidad como aceptada por el owner.

## 5. Validación humana asistida

El agente prepara las herramientas y explica cómo utilizarlas; el owner realiza las verificaciones que aportan criterio y aprendizaje. No sustituirlas por un resumen de tests ni por la ejecución silenciosa del agente.

Según la naturaleza del cambio:

- API: preparar comandos curl, archivo HTTP, Postman u otra herramienta ya disponible; explicar método, ruta, headers, payload, respuesta esperada, errores y cómo reutilizar IDs.
- Persistencia: consultas de lectura, esquema, relaciones, constraints, migraciones, comprobar registros antes y después; diferenciar verificar una fila de demostrar durabilidad tras reinicio.
- UI: flujo de usuario, carga, errores, validaciones, navegación, accesibilidad y comportamientos inesperados.
- Infraestructura: comandos seguros, configuración, logs, healthchecks, recuperación y condiciones de fallo.

Usar datos sintéticos y entornos aislados. No operar sobre bases reales ni restaurar o borrar datos sin aprobación. Mantener secretos fuera de comandos compartidos, logs y repositorio. Cualquier seed, script auxiliar o dependencia nueva debe estar dentro del alcance aprobado.

Para cada escenario útil: objetivo, pasos/comandos, resultado esperado, resultado observado por el owner y cómo investigar discrepancias. No inventar evidencia ni marcar como realizada una prueba pendiente.

La exploración manual también sirve para descubrir requisitos ausentes. No convertir cada observación automáticamente en nueva funcionalidad aprobada.

## 6. Learning checkpoint y onboarding

Antes del cierre de un cambio relevante, el agente debe facilitar que el owner comprenda lo implementado:

- Mapa breve de archivos y símbolos, agrupados por responsabilidad.
- Un recorrido vertical de datos o ejecución, desde el punto de entrada hasta el efecto y respuesta.
- Contratos, invariantes, librerías y patrones relevantes, con el motivo de su uso.
- Pruebas: escenario, aserción, dependencias reales/simuladas, qué garantiza y qué no.
- Errores significativos: síntoma, evidencia, causa confirmada o hipótesis, cambio aplicado y comprobación posterior.
- Cómo modificar o diagnosticar esa funcionalidad.

Para una aplicación existente o compleja, realizar Technical Onboarding en sesión de solo lectura: visión general, arranque, transporte/middlewares, dominio, persistencia, frontend si aplica, testing, debugging y workflows. Primero un mapa; después profundizar mediante preguntas y código real. No volcar todos los archivos ni duplicar los documentos de arquitectura.

Objetivo práctico: poder ubicar un cambio, explicar las responsabilidades y validar una modificación. Reservar algunas tareas para implementación propia (C) y evitar depender exclusivamente de futuras explicaciones.

## 7. Arquitectura y decisiones

El stack se define por necesidades de cada proyecto y se aprueba explícitamente. No imponer monolito modular, Go, React, SQLite, AWS ni ningún otro componente por haber funcionado en un proyecto anterior.

Evaluar límites, cohesión, acoplamiento, contratos, dirección de dependencias, integridad, seguridad, operación y coste de evolución. Introducir patrones solo cuando resuelvan un problema identificado; evaluar ahora/diferir/descartar. No crear adaptadores vacíos ni infraestructura futura por anticipación.

Registrar decisiones significativas mediante ADR: contexto, alternativas, decisión, justificación, consecuencias y estado. Distinguir decisión aceptada de capacidad implementada. Si una decisión cambia, conservar su historia y referenciar la que la sustituye.

## 8. Documentación y fuentes de conocimiento

Estructura orientativa; adaptar rutas a las convenciones del repositorio. No crear archivos vacíos o redundantes.

```text
AGENTS.md                   # Instrucciones estables del agente
README.md                   # Introducción, setup, ejecución, enlaces
docs/
   PRODUCT_CONTEXT.md      # Propósito, necesidades y alcance del producto
   STATUS.md               # Checkpoint actual y siguiente tarea
   ARCHITECTURE.md         # Arquitectura realmente implementada
   CODEBASE_MAP.md         # Rutas, símbolos, responsabilidades y flujos
   DOMAIN.md               # Entidades, relaciones e invariantes (si aplica)
   specs/                  # Comportamiento esperado y aceptación
   adr/                    # Decisiones técnicas significativas
   RUNBOOK.md              # Operación, diagnóstico y recuperación (si se justifica)
   TECH_STACK.md           # Tecnologías y razones (si no basta con arquitectura/ADR)
   features/               # Guías verticales específicas (si hacen falta)
prompts/                   # Plantillas de delegación, no reglas permanentes
.agents/skills/            # Ejemplo de ruta; verificar soporte del agente
.opencode/agents/          # Ejemplo para OpenCode; verificar versión y permisos
```

La spec define lo esperado, el código y pruebas muestran lo implementado, el ADR registra por qué se decidió, el mapa facilita localizarlo, STATUS registra el avance y AGENTS.md define cómo trabajar. Si hay discrepancias, registrarlas y resolverlas con el owner; no cambiar un requisito únicamente para que coincida con código incorrecto.

### Documentation Impact Assessment

Evaluación obligatoria al cerrar cada tarea de implementación; actualización condicional.

- Revisar diff y responsabilidades afectadas, no releer todos los documentos por cada cambio.
- Actualizar solo lo que cambió en comportamiento, arquitectura, dominio, contratos, dependencias, configuración u operación.
- Registrar ADR nuevo o sustituido si la decisión lo justifica.
- Documentar código real; distinguir futuro, parcial, implementado, verificado.
- Preferir enlaces y una fuente principal por tipo de información. Comentarios de código para invariantes y decisiones no evidentes, no para repetir sintaxis.
- Reportar documentos modificados o indicar brevemente que no hay impacto significativo.

STATUS se actualiza en checkpoints y handoffs relevantes, no necesariamente por cada modificación trivial.

## 9. Skills y subagentes

La documentación contiene conocimiento; una skill enseña un procedimiento; un subagente asume una responsabilidad con contexto y permisos propios.

Skills candidatas, a seleccionar por necesidad: modelado de dominio, ingeniería del stack, diseño frontend, especificación y aceptación, testing, revisión y navegación del proyecto. Inspeccionar fuente, licencia, compatibilidad y referencias de skills externas antes de incorporarlas. Evitar duplicar AGENTS.md.

### Skill transversal: project-navigation

1. Clasificar la consulta (comprensión, diagnóstico, cambio, impacto).
2. Consultar mapa y documentos pertinentes.
3. Localizar entrada y seguir dependencias relevantes, verificando código real.
4. Identificar contratos, invariantes, librerías, archivos y símbolos.
5. Identificar riesgos y pruebas relacionadas.
6. Entregar evidencia, hipótesis y límites. No modificar código en consultas explicativas sin permiso.

Cargar skills por necesidad; instrucciones generales pueden orientar su selección, y el owner puede pedir una explícitamente. Verificar que el agente instalado pueda descubrirlas y cargarlas.

Subagentes candidatos: architecture, domain, security, database, quality y codebase navigator. Crear solo perfiles útiles, no todos por obligación. Preferir revisión de solo lectura con permisos reales comprobados; informes por severidad, evidencia, impacto y recomendación. El agente principal decide y verifica correcciones. No lanzar todos los revisores para cada cambio. Configurar modelo explícito cuando sea posible para evitar heredar un modelo caro accidentalmente.

## 10. Calidad, seguridad y datos

- Pruebas proporcionales: unitarias, integración, contratos, UI/E2E y regresiones según responsabilidad. No confundir tests con lint/build ni cobertura con ausencia de defectos.
- Seguridad: threat assessment según exposición, validación autoritativa, control de acceso, secretos, dependencias, logs, límites y configuración segura. Diferenciar riesgo potencial, hallazgo confirmado y no evaluado.
- Persistencia: constraints, transacciones cuando sean necesarias, migraciones versionadas y prueba de evolución; backups consistentes y restauración comprobada antes de depender de datos reales.
- No crear recursos facturables, desplegar externamente, ejecutar migraciones destructivas, acceder a secretos o borrar datos sin autorización.
- Registrar exactamente qué se probó y qué no. Los reviewers no reemplazan evidencia determinista ni aceptación humana.

## 11. Git y checkpoints

Política inicial semiautomática: el agente propone el commit; el owner autoriza; el agente ejecuta únicamente el commit aprobado.

- Inspeccionar Git al inicio. Preservar cambios existentes, staged y trabajo incompleto.
- Commits atómicos y coherentes; Conventional Commits si encaja con el repositorio.
- Validación proporcional, revisión del diff, evaluación documental y checkpoint antes de proponer commit.
- Propuesta: alcance, archivos, mensaje, resultados y pendientes. No staging indiscriminado, secretos, bases reales, backups ni dependencias generadas.
- No confundir WIP con incremento aceptado. Un WIP explícito y autorizado puede proteger trabajo incompleto. Documentación válida puede guardarse aunque exista un fallo previo de código no relacionado.
- No amend, reset destructivo, reescritura de historial, push o eliminación de cambios sin autorización.
- Evolución opcional: commits locales automáticos para tareas de bajo riesgo, solo tras acuerdo explícito y controles verificables.

## 12. Sesiones, contexto y presupuesto

Usar modelos habituales económicos/intermedios; reservar modelos frontera para problemas cuya complejidad, incertidumbre o riesgo justifique su coste. No fijar precios, nombres ni cuotas en este documento: dependen del proveedor y cambian. Revisar saldo real y límites antes de delegaciones grandes.

- Mantener sesión para continuar trabajo interrumpido o tareas muy relacionadas cuando el historial aporta valor.
- Nueva sesión al cambiar de objetivo, feature independiente, milestone o revisión que requiera independencia; también cuando el historial sea excesivo respecto al valor restante.
- Compactar cuando sea útil y esté soportado. No asumir que se envía siempre todo el historial ni que cambiar de modelo conserva la caché.
- No borrar sesiones históricas útiles solo por abrir otra.
- Preferir inspección focalizada y comandos deterministas a repetir exploraciones y auditorías costosas.
- Tras intentos repetidos sin progreso, detenerse, diagnosticar y decidir si escalar o cambiar de estrategia.
- Mantener contexto dentro del repo: ninguna sesión debe ser la única fuente de decisiones importantes.

Handoff mínimo: milestone, alcance aprobado, commit/estado Git, cambios incompletos, spec/ADRs, resultados y comandos, riesgos, aceptación manual pendiente o realizada, siguiente tarea y criterios. Verificar contra el repositorio; no tratar reportes anteriores como comprobaciones nuevas.

## 13. Definition of Done proporcional

Para un incremento relevante:

- [ ] Alcance y criterios cumplidos o pendientes explícitos.
- [ ] Validaciones automáticas pertinentes ejecutadas y registradas.
- [ ] Riesgos y regresiones revisados; sin cambios no autorizados.
- [ ] Explicación técnica y errores relevantes comprendidos al nivel necesario.
- [ ] Validación manual del owner realizada cuando corresponda, o pendiente registrada.
- [ ] Impacto documental evaluado y documentos afectados sincronizados.
- [ ] Checkpoint actualizado y propuesta Git presentada.
- [ ] Aprobación del owner cuando sea requerida.

Para cambios pequeños, aplicar solo las comprobaciones pertinentes y una explicación breve. No confundir código implementado, software probado y funcionalidad aceptada.

## 14. Aplicación a otro proyecto

Este archivo es una referencia de proceso, no se debe copiar íntegramente a AGENTS.md ni imponerlo automáticamente sobre reglas ya existentes.

1. Inspeccionar instrucciones, documentación, stack, estado Git y harness actuales.
2. Identificar qué prácticas ya existen, qué falta y qué no aplica.
3. Proponer adopción mínima, conflictos y decisiones del owner, sin reestructurar código.
4. Con aprobación, integrar reglas estables en AGENTS.md, crear documentación necesaria y adaptar skills existentes.
5. Aplicar el nuevo workflow al siguiente incremento, no repetir toda la implementación anterior.
6. Revisar la utilidad real y ajustar. Si una regla genera ceremonia o consumo sin valor, simplificarla.

### Prompt de transferencia (copiable)

> Lee AI_ENGINEERING_PLAYBOOK_V0.1.md como propuesta metodológica, no como requisito técnico del producto. Inspecciona las instrucciones, documentación, estado y harness de este proyecto. Identifica prácticas existentes, carencias, incompatibilidades y lo que no aplica. Propón una adopción mínima priorizando modalidad B, validación manual asistida, navegación del código, impacto documental, checkpoints y política Git. Conserva el stack, requisitos y decisiones válidas. No modifiques código ni archivos, no instales dependencias ni ejecutes subagentes. Presenta los cambios propuestos y detente para aprobación. Responde en español.

## 15. Evolución de la plantilla

Mantener una copia maestra fuera de los repositorios de producto. Cada proyecto adopta una versión y adapta su workflow; no sincronizar cambios automáticamente sin revisar conflictos. Registrar aprendizajes transferibles (qué funcionó, qué falló, por qué y qué cambiar), sin incorporar datos privados, rutas personales ni decisiones específicas de un producto.

**Pendiente de validar:** esta versión recoge experiencias iniciales y prácticas propuestas. Todavía no demuestra que todos los checkpoints, revisores o mecanismos de ahorro funcionen en todos los proyectos. Evaluar el coste y beneficio con uso real.
