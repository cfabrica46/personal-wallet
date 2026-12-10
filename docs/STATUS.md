# Estado actual

**Dirección:** completar los backends antes de retomar el frontend. El último incremento autorizado fue MVP-04 backend/API/SQLite; la tarea actual es documental. No hay un siguiente incremento de código autorizado.

## Implementación y aceptación del owner

| Capacidad | Implementación | Aceptación / recorrido sintético |
|---|---|---|
| MVP-01 · Apertura y correcciones UX | UI → API → SQLite | Aceptadas. |
| MVP-01 · Ingresos/gastos | Integrados por cuenta | [Pendiente](specs/financial-tracker.md#validación-manual-ingresos-y-gastos). |
| MVP-01 · Transferencias de igual moneda | Integradas | [Pendiente](specs/financial-tracker.md#validación-manual-transferencias). |
| Resto de MVP-01 | Conversiones/fees, reversas/ajustes, edición/archivo, categorías de ingreso, historial global y reportes por API | [Backend pendiente](specs/tracker-backend.md#validación-por-api). Faltan interfaz, dashboard visual y recorrido FT-01–12/M1–M5. |
| MVP-02 · Cuentas virtuales | PW-01–07 integrados | [Pendiente](specs/patrimonial-wallet.md#validación-manual-billetera). |
| MVP-03.1 · Presupuesto mensual | Integrado | [Pendiente](specs/budget-liquidity.md#validación-manual-presupuesto-mensual). |
| MVP-03.2 · Ciclos y periodos | Integrado | Aceptado. |
| MVP-03.3 · Planes y pagos | Integrado | Aceptado. |
| MVP-03.4 · Liquidez | Integrada | [Pendiente](specs/budget-liquidity.md#validación-manual-liquidez). |
| BL-04 · Correcciones por periodo | Backend dentro de MVP-01 | [API pendiente](specs/tracker-backend.md#validación-por-api); faltan integración UI, E2E y aceptación manual. |
| MVP-04.1–04.3 · Cobros, reglas/preview y confirmación | Backend/API/SQLite | [API pendiente](specs/income-distribution.md#validación-por-api); frontend pospuesto, sin aceptación integrada. |

## Última verificación de aplicación registrada (2026-12-08)

- MVP-04: pasaron Go race, build, vet, verificación de módulos y repetición concurrente; gofmt sin diferencias. Servicios, HTTP y migración desde 0010 cubrieron ID-01–07, rollback, replay, fechas, valores límite y rechazos de origen.
- Smoke y recorrido sintético por API contra el ejecutable real: IP/localhost, respuesta descartada, reintento y reinicio. Dos cobros, un reparto: patrimonio 10000, fondo 4000, Sin asignar 6000 en unidades menores; snapshot conservado.
- La última suite web registrada antes de MVP-04 pasó 28/28 casos Chromium, con UI compilada/Vite × IP/localhost. No se reejecutó en MVP-04 ni verifica las capacidades sin UI. Sin prueba de corte real de red, gran volumen, otros navegadores o accesibilidad completa.

## Pendientes y siguiente decisión

- El owner puede contrastar los recorridos pendientes y registrar resultados o discrepancias. Ni las pruebas ni el permiso de continuar aceptan un tramo anterior.
- Sin export/restore verificado: solo datos sintéticos. Reiniciar el proceso no demuestra recuperación de backups ni durabilidad frente a caídas. Revisar onboarding antes de usar una base legacy con cuentas sin timezone.
- La edición avanzada y el archivo de fondos/grupos requieren política propia. El contrato de cobros no permite anular repartos ni revertir planes cerrados o ingresos ya repartidos.
- MVP-05 requiere decisión sobre cortes, ajustes y observaciones obsoletas, formato/restauración y alcance autorizado; ver [decisiones abiertas](specs/reconciliation-recovery.md). No iniciar MVP-05 ni el frontend pospuesto sin nueva autorización.
