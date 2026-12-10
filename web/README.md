# Frontend · React, TypeScript y Vite

[Arranque desde la raíz](../README.md#arranque-local): la UI compilada se sirve desde Go; en desarrollo Vite conserva el origen del navegador y envía `/api` al backend local mediante [vite.config.ts](vite.config.ts).

## Navegación

- [src/main.tsx](src/main.tsx) compone la pantalla, mantiene selección y datos de consulta en estado React y coordina su recarga tras una mutación.
- [src/forms.tsx](src/forms.tsx) separa timezone y apertura; [MovementForm](src/MovementForm.tsx) trabaja sobre la cuenta seleccionada. Cada formulario conserva valores, errores por campo y foco. Un placeholder no es un valor enviado.
- [TransferPanel](src/TransferPanel.tsx) separa edición, resumen y confirmación. [VirtualWallet](src/VirtualWallet.tsx) muestra el propósito del dinero por moneda.
- [BudgetPanel](src/BudgetPanel.tsx) trata meses calendario; [PlanningPanel](src/PlanningPanel.tsx), ciclos y subperiodos. [PlansPanel](src/PlansPanel.tsx) gestiona planes y pagos; [LiquidityPanel](src/LiquidityPanel.tsx) presenta el desglose calculado por el servidor.
- [src/api.ts](src/api.ts) concentra DTOs de la UI y `fetch`; `ApiError` conserva status, código y campo. Para saber qué capacidades backend aún no tienen controles, consultar [STATUS](../docs/STATUS.md).

## Dinero y recuperación de solicitudes

[src/money.mjs](src/money.mjs) convierte texto decimal a unidades menores y formatea mediante `BigInt`. Mantener strings exactos en JSON, también al mostrar agregados mayores que `Number.MAX_SAFE_INTEGER`. La fecha financiera de hoy procede del backend para la timezone configurada.

Un rechazo de validación permite corregir sin perder los valores. Si se desconoce el resultado del envío, recuperar de `sessionStorage` el intento original en la misma pestaña/origen y repetir con la misma clave y contenido. Tras un éxito confirmado con fallo al refrescar, repetir solo el GET. Cambiar de alias cambia el origen; cerrar la pestaña no es un mecanismo de recuperación. El servidor es la autoridad sobre saldos y deduplicación.

## Verificación desde `web/`

```sh
npm test
npm run build
npm run test:e2e
```

Usar las dependencias del lockfile (`npm ci`). El build comprueba TypeScript antes de Vite. Playwright requiere Chromium instalado (`npx playwright install chromium` durante la preparación autorizada del entorno).

[tests/money.test.mjs](tests/money.test.mjs) verifica conversión exacta. [tests/e2e](tests/e2e/) usa Chromium con proceso Go y SQLite temporales; `origins.spec.ts` cubre compilado/Vite por IP/localhost. Hay casos de reinicio, respuesta perdida y consulta fallida tras confirmación. La revisión de dependencias usa `npm audit` cuando se autoriza acceso al registro. Los traces y capturas quedan en `test-results/`; no son pruebas de restore ni de otros navegadores.
